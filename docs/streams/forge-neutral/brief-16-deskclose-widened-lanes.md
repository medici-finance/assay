---
brief: assay:assay:forge-neutral:16
title: deskclose widened lanes — author-App self-withdraw, verifier reopen+close on verify-gate, and manifest as the documented human-ruled batch lane
why: >-
  `deskclose`'s mode set is deliberately closed to the four lanes R-1 grants
  (`docs/streams/forge-neutral/brief-13-write-verbs-c-deskpr-deskfile-deskclose.md` re-seated
  it onto the forge resolver; nothing in that brief widened what it may DO). Three gaps have
  since shown up in real operation: an author-App with a superseded or abandoned draft has no
  way to withdraw its OWN proposal without a human closing it by hand; a verifier re-running a
  `verify-gate` cycle has no way to toggle the card's state as part of that cycle; and the
  `manifest` mode — already the batch lane, per `deskclose --help` — has never been written down
  as the SANCTIONED path for a human-ruled batch, so operators keep re-deriving whether it is safe
  to use for that. This brief specifies all three, each scoped to be no wider than the identity
  and control structure already in place: it grants no new AUTHORITY, only new WHENs for
  authority the roster and the forge already assign.
wave: 4
depends: ["forge-neutral/13"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: >-
  All three lanes are widened WITHIN the identity model `forge-neutral/13` already put a human
  gate on, not past it. (a) an App closing its own draft PR is bounded by the same
  login-AND-numeric-id pin `authority.go` already uses for the blessing authority
  (`IsBlessAuthorityIDStrict`) — applied here to the App's OWN roster-bound identity, never a
  caller-supplied one — so the widening cannot let the App act on anyone else's item. (b) the
  verifier's reopen+close is scoped to the `verify-gate` label AND backed by a SERVER-SIDE,
  independent control this brief does not touch and is forbidden from touching
  (`.github/workflows/verify-gate-close.yml:113-125` unconditionally reopens any close whose
  `sender.type` is not `User` or whose login is off the human allowlist) — so even a defect in
  this lane's own gate cannot let a bot complete the human sign-off; the human-only surface stays
  human-only for the reason the design principle below names, not because deskclose declines to
  try. (c) is a documentation change to an ALREADY-SHIPPED lane whose authorization (a
  blessing-authority comment carrying the row set's digest, `authority.go:254-276`) is unchanged
  by this brief. No new identity is trusted, no existing refusal is loosened, and the one new
  server-reaching write (`ReopenIssue`) is reversible by construction (a close undoes it). A human
  reviewer confirms these boundaries hold; a model can verify the code proves them (rows 1-17).
domain: complicated
issues: [984, 992]
schema: brief-v2
authored: 2026-09-13 by forge-neutral authoring session
sources:
  - "docs/streams/forge-neutral/brief-13-write-verbs-c-deskpr-deskfile-deskclose.md — the resolver
    re-seat this brief builds on: `mintedRole`, `forgeForFn`, `RoleAppLogin`, and the `item` shape
    all come from it unchanged"
  - "tools/desk/cmd/deskclose/main.go:1-40 — the two-gate design (`THE RULING GATE`, `THE MANIFEST
    GATE`) this brief adds a THIRD kind of gate beside, never inside: self-withdraw and
    verify-gate-refire authorize on IDENTITY + STRUCTURE, not on a fetched human artifact, because
    neither closes another party's item"
  - "tools/desk/cmd/deskclose/github.go:11-13 — \"There is no merge verb, no reopen verb and no
    edit verb anywhere in this package\" — true as of `forge-neutral/13`; this brief is the first
    to add a reopen, and states why that line's invariant survives in spirit (the reopen is
    always paired with a close in the SAME narrow lane, never a free-standing capability)"
  - "#984 — a live confirm-path defect in the EXISTING two-role superseded lane (`--by` ref-form
    mismatch reads as a disagreement; `deskdisposition read`'s `gh` subprocess 401s under
    deskclose's ambient-isolated shell) that stalled a real reviewer confirm. A fix is proposed in
    #991 (open, not yet merged at authoring time). Cited as prior art for why this brief specifies
    each new lane's negative paths as carefully as its happy path: a lane that is right on the
    forge-neutral migration's transport but wrong on one string-comparison or one subprocess
    environment variable still blocks the human it exists to relieve."
  - "tools/desk/internal/deskkit/trust.go:151 — `VerifyGateLabel = \"verify-gate\"`; the label lane
    (b) is scoped to"
  - "tools/desk/internal/deskkit/roletoken.go:40 — `loopTokenRoles[\"verify-desk\"] = \"verifier\"`,
    the loop-to-role binding that gives a verify-desk session the `verifier` role this brief keys
    lane (b) on"
  - ".github/workflows/verify-gate-close.yml:85-130 — the human-allowlist close guard: ANY close of
    a `verify-gate`-labelled issue by a non-`User` sender or an off-allowlist login is reopened and
    commented on, unconditionally. This is the independent, server-side layer lane (b)'s gate-why
    cites and this brief must not weaken (a Ground Rule below forbids touching
    `.github/workflows/*` at all)"
  - "tools/desk/internal/deskkit/forgeidentity.go:37-52 — `BotIdentity{Forge, ForgeInferred, Slug,
    ID}`; `ID` is the roster-pinned numeric bot user id, 0 when unpinned — the same shape
    `authority.go`'s `IsBlessAuthorityIDStrict` pins a HUMAN by; lane (a) pins an APP by it"
  - "tools/desk/internal/deskkit/forge.go:864-865 — `CloseIssue(repo, number, stateReason)` is the
    only lifecycle-write op on the frozen `Forge` interface today; no `ReopenIssue` exists"
  - "docs/streams/forge-gitlab/inventory.md — the frozen op table, 37 rows on current main; this
    brief appends row 38"
  - "freshness-checked 2026-09-13 @ this branch's base — `grep -n Reopen tools/desk/internal/deskkit/forge.go
    tools/desk/internal/deskkit/forge_github.go tools/desk/internal/deskkit/forge_gitlab.go`
    returns nothing; `grep -n 'no reopen verb' tools/desk/cmd/deskclose/github.go` returns
    `github.go:13`; `.github/workflows/verify-gate-close.yml` lines 85-130 read as quoted above"
exec-tier: strong
exec-tier-why: "each lane adds a NEW way something may be closed, and the whole package's safety
  property is that every closure traces to an authority deskclose fetched and verified. A subtle
  error here — a login check with no id pin, a role check that admits an unresolved role, a label
  check matched case-sensitively against a forge that lowercases labels — reads as a working
  feature in every happy-path test and widens who may close what."
consumers:
  - "tools/desk/internal/deskkit/forge.go: follow-up forge-neutral/16 (`ReopenIssue` is added to the
    frozen seam, both backends, consumed by lane (b) — this is a docs-only authoring PR; the code
    lands in this brief's own implementation phase)"
  - "tools/desk/cmd/deskclose: follow-up forge-neutral/16 (two new modes — `self-withdraw`,
    `verify-gate-refire` — plus the manifest documentation; the existing
    `duplicate`/`superseded`/`review-request` behavior stays UNCHANGED when that implementation
    lands; this authoring PR carries no code)"
  - "docs/streams/forge-gitlab/inventory.md: follow-up forge-neutral/16 (row 38, appended when
    `ReopenIssue` ships, not by this authoring PR)"
  - ".github/workflows/verify-gate-close.yml: out-of-scope (MUST NOT CHANGE — it is the independent
    server-side layer lane (b)'s safety argument depends on; a Ground Rule below forbids touching
    any `.github/workflows/*` file)"
  - "docs/streams/forge-neutral/brief-13-write-verbs-c-deskpr-deskfile-deskclose.md: fixed-here
    (the `unblocks:` edge `newbrief` wrote there is graph housekeeping for this brief's `depends:`,
    and IS part of this authoring PR's diff; no other content in brief 13 changes)"
version: 4
id: 9abfee7a-f0af-48d7-89aa-e36cf5d67ddb
---

# Brief 16 — deskclose widened lanes

## Design principle (quoted verbatim, per the series tracking issue #992)

> every desk action a human does through the forge CLI today gets a desk verb with a
> forge-neutral mapping; the human-only ones stay human-only because SERVER-SIDE permissions
> make them so, not because the desk lacks a verb.

Lane (b) below is this principle in its most literal form yet in the series: the desk GAINS a
verb (verifier reopen+close on a `verify-gate` issue), and the human-only surface it looks like it
touches — completing the sign-off that flips a brief `verified → done` — stays human-only anyway,
because `.github/workflows/verify-gate-close.yml` enforces that server-side and this brief does
not touch that file. The verb is real; the authority it cannot grant itself is also real, and nailing
down which is which is most of this brief's content.

## Context

files:
- `tools/desk/cmd/deskclose/verbs.go` — the closed mode set (`modes()`, `rowModes()`), the `splitPositionals`/`common`/`closeReq` shapes, `applyClose`.
- `tools/desk/cmd/deskclose/authority.go` — `gateFor`/`authorize` (the R-1 ruling gate), `IsBlessAuthorityIDStrict`'s login+id pin pattern this brief mirrors for App identity.
- `tools/desk/cmd/deskclose/superseded.go` — `resolveCaller`'s three-answer shape (could-not-check / refused / a role), which lane (a) and (b) each reuse in their own narrower form; `roleWorker`/`roleReviewer` constants sit beside the new `roleVerifier` this brief adds.
- `tools/desk/cmd/deskclose/forge.go` — `mintedRole`, `forgeForFn`, `githubCustodyMint`: the already-minted session-role App token both new lanes act under. Neither lane changes custody.
- `tools/desk/cmd/deskclose/github.go` — `fetchItem`/`postComment`/`closeItem`, and the package doc's *"no merge verb, no reopen verb and no edit verb"* line this brief is the first to revise (a `reopenItem` helper is added beside `closeItem`, never a general one — it has exactly one caller, the verify-gate-refire mode).
- `tools/desk/cmd/deskclose/disposition.go` — `requireTerminalDisposition`, which lane (a) deliberately does NOT call (see facts below).
- `tools/desk/cmd/deskclose/manifest.go` — `authorizeManifest`, `manifestApprovalPhrase`, `Digest()`: unchanged code, the subject of lane (c)'s documentation.
- `tools/desk/cmd/deskclose/main.go` — the `usage` const; each new mode is added to it, and the manifest line gains the "documented human-ruled BATCH lane" phrasing lane (c) asks for.
- `tools/desk/internal/deskkit/forge.go`, `tools/desk/internal/deskkit/forge_github.go`, `tools/desk/internal/deskkit/forge_gitlab.go` — `ReopenIssue` added to the frozen seam (both backends).
- `docs/streams/forge-gitlab/inventory.md` — row 38 appended.

single-point-of-failure: for lane (a) the single control is the AUTHORSHIP PIN — get it wrong
and an App can close a draft it did not open. It is backed by a second, independent layer: the
backend's own write scope (an installation token can only write where its App is installed; a
close attempt against a repo the App has no access to 404s before the pin is even relevant) and
the unchanged decision-label absolute refusal (`refuseDecisionItem`, called from every mode
including these two). For lane (b) the single control is the ROLE+LABEL pin, and its independent
second layer is NOT in this codebase at all — it is the server-side allowlist guard in
`verify-gate-close.yml`, which this brief is forbidden from touching and which trips on a
completely different signal (`github.event.sender.type`, read by GitHub itself from the token
that made the API call) than anything deskclose's own gate computes. A defect in deskclose's role
check and a defect in the GitHub Actions guard would have to fail in the SAME direction, in two
different systems maintained by two different parties, for the human sign-off to be
completable by a bot.

facts:
- The closed mode set is enumerated in exactly one place (`verbs.go:17-26`, `modes()`) and
  echoed by the dispatcher's `default` arm (`main.go:163-168`, *"the mode set is CLOSED"*) and the
  `usage` const. A new mode must appear in all three or the dispatcher's refusal message
  (`modeList()`) would lie about what actually runs.
- `rowModes()` (`verbs.go:30-33`) is deliberately narrower than `modes()` — `manifest` cannot
  contain a manifest row, "a recursion with a human authorization at only one level of it." This
  brief's two new modes are ALSO excluded from `rowModes()`: neither is a human-ruled batch
  primitive, so neither belongs in a manifest row. `parseManifest`'s row-mode validator
  (`manifest.go:159-161`) enforces this from the same list, so the exclusion is structural, not a
  second list to keep in sync.
- `applyClose`'s `verifyLane` (`verbs.go:354-419`) calls `requireTerminalDisposition` for EVERY
  PR-mode close (`verbs.go:369-378`) — a worker's recorded finding that this PR is done with. That
  precondition is right for `superseded`/`review-request`, where deskclose closes SOMEONE ELSE'S
  work on a third party's finding. It is the wrong shape for lane (a): an author withdrawing its
  OWN unreviewed draft is not acting on a worker's finding about the PR's fate: it is exercising
  the same authority a human already has over their own PR, no finding required. Lane (a) is
  therefore NOT implemented as a new case inside `verifyLane`/`applyClose`; it is its own function
  (`applySelfWithdraw`) sharing `postComment`/`closeItem`/`refuseDecisionItem`/`allowWrite`, but
  running its OWN precondition chain, described in Task 2.
- `gateFor`/`authorize` (`authority.go:220-239`) is the R-1 ruling gate, called once per PROCESS
  (`cachedGrant`, `verbs.go:244-256`) from every existing mode. R-1 grants the desk authority to
  close OTHER people's items in narrow lanes. Lane (a) and lane (b) do not exercise that grant —
  neither closes an item belonging to someone other than the acting identity's own established
  authority over it (its own draft; a process card the desk's own CI files) — so NEITHER calls
  `gateFor`. This is a structural claim, not an oversight, and Task 2/3 each carry a negative-path
  Verify row proving R-1 being UNSIGNED does not block either lane.
- `Issue.Author` and `PullRequest.Author` are both `Account{Login, ID}` (`forge.go:62-65,84`).
  `PullRequest` already carries `Draft`, `Labels` and `State` (`forge.go:74,96-100`) in the SAME
  read `GetPullRequest` returns — lane (a) needs exactly one forge read, not two, and adds no new
  `Forge` operation.
- `RoleAppLogin(role)` returns the rendered login only (`trust.go:517-527`); the numeric id lives
  in the roster's `BotIdentity` (`forgeidentity.go:37-52`, `ID int64 // 0 when unpinned`), reached
  via `Config.RoleBotIdentity(role)` (`forgeidentity.go:203`). `RoleBotCommitIdentity` already
  reads BOTH fields together to build a commit address (`trust.go:551-569`); lane (a)'s authorship
  pin is the same two-field read used for a COMPARISON instead of a construction — login for the
  cheap check, id for the one that cannot be spoofed by a same-named account (the exact shape
  `IsBlessAuthorityIDStrict` already uses for the human blessing authority, `authority.go:209-216`).
- `SameActor` (`prstate.go:142-146`) normalizes the `[bot]`/`app/` renderings before comparing —
  the same function `superseded.go`'s two-role check already uses to keep a worker from proposing
  and confirming under renderings of the same App. Lane (a) reuses it rather than a second
  string-compare.
- `loopTokenRoles["verify-desk"] = "verifier"` (`roletoken.go:40`) already exists; a verify-desk
  session's minted App role IS `verifier` today, unused by deskclose (`resolveCaller`'s `switch
  mintedRole` in `superseded.go:124-136` only matches `roleReviewer`/`roleWorker`, refusing
  anything else — a verifier session hitting `deskclose superseded` today gets that refusal, and
  correctly so: the two-role lane is not this brief's business). Lane (b) is the first deskclose
  code path a `verifier` role identity may run.
- `VerifyGateLabel = "verify-gate"` (`trust.go:151`) is the ONE label lane (b) is scoped to.
  Nothing about this brief widens what counts as a `verify-gate` issue or how it gets that label —
  `verify-gate-open.yml` still owns filing it.
- `.github/workflows/verify-gate-close.yml:113-125` reopens and comments on ANY close of a
  `verify-gate`-labelled issue whose `sender.type != "User"` or whose login is off
  `ASSAY_BLESS_LOGIN`, and fails the job non-zero so no later step advances a brief to `done`. The
  job's `if:` (line ~46, `contains(github.event.issue.labels.*.name, 'verify-gate')`) fires on
  EVERY such issue regardless of who filed it, so this guard reaches whatever issue lane (b)'s
  close touches, not only the one card `verify-gate-open.yml` itself files. `RoleAppLogin`'s
  rendering (`<slug>[bot]`) is a bot-shaped login by construction, so `sender.type` for a
  deskclose-driven close is always `Bot` — this lane's close can therefore NEVER pass that guard.
  Lane (b) is written knowing this, not despite it: see the design-principle note above.
- Manifest's authorization (`authority.go:254-276`, `authorizeManifest`) already requires an
  `authorized-by:` comment authored by the roster-pinned blessing authority AND carrying the
  manifest's own content digest (`Digest()`, `manifest.go:45-51`, covering issue/mode/target/mined
  per row). When that comment IS the ruling's own sign-off — the ordinary case for "many stale or
  duplicate items closed under one ruling" — the ruling's URL is not a separate field to add: the
  `authorized-by:` URL already names the exact comment doing double duty as the ruling's sign-off
  AND the batch's authorization, and the digest binds it to this exact row set. Nothing here is
  under-specified; it has never been written down as the intended shape for that scenario, which
  is lane (c)'s whole deliverable.
- `TestNoForceEscapeHatch` (referenced in `main.go:36`, *"THERE IS NO --force, NO --yes, AND NO
  ENVIRONMENT OVERRIDE"*) pins the package-wide invariant. Both new modes add zero flags of that
  shape; Task 2 and Task 3 each name their full flag surface so this is checkable by inspection.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Do NOT touch any file under `.github/workflows/`. Lane (b)'s entire safety argument is that
  `verify-gate-close.yml` is untouched and independent; a diff that edits it invalidates this
  brief's gate-why and must be split into a separately-reviewed change.
- No new mode may add a `--force`, `--yes`, environment override, or any other flag that lets a
  refusal be bypassed rather than satisfied.
- `duplicate`, `superseded`, `review-request` and `manifest`'s existing behavior is UNCHANGED.
  Every existing test in the package stays green unmodified.

## Task

### 1. Add `ReopenIssue` to `Forge`, both backends, consumed by lane (b) in this change
`ReopenIssue(repo ForgeRepo, number int) error` — GitHub `PATCH /repos/{o}/{r}/issues/{n}`
`{"state":"open"}`; GitLab `PUT /projects/:id/issues/:iid` `state_event=reopen`. Mirrors
`CloseIssue`'s shape (`forge.go:864-865`) exactly, minus a state-reason parameter (GitHub's
`state_reason` is a close-time field only; reopening clears it). Record it in
`docs/streams/forge-gitlab/inventory.md` as row 38, and give it a both-backend golden contract
case beside `CloseIssue`'s. This is the only new operation this brief adds — lanes (a) and (c)
need none.

### 2. `self-withdraw` — author-App self-withdraw on its own superseded/abandoned draft
```
deskclose self-withdraw -R <owner/repo> <N> --because {superseded|abandoned} [--by <ref>]
```
- `--because superseded` requires `--by <ref>` (the item that replaces this one — recorded in the
  close comment, NOT verified merged: unlike `superseded`/`review-request`, this is the author's
  own claim about its own item, the same as a human closing their own PR needs no second party to
  confirm the reason). `--because abandoned` refuses a `--by`.
- `applySelfWithdraw`'s precondition chain, in order (mirroring `applyClose`'s fixed-order
  comment, `verbs.go:263-276`, but its OWN chain, not a branch inside `verifyLane`):
  1. `GetPullRequest` (not `GetIssue` — this lane only ever acts on a PR; an issue number is a
     could-not-check "not a pull request" refusal, since `GetPullRequest` on an issue number
     fails to resolve).
  2. Already closed → idempotent no-op (unchanged pattern).
  3. `refuseDecisionItem` against the read's own `Labels` — UNCHANGED, absolute, in this mode too.
  4. Not a draft (`!pr.Draft`) → refused: *"self-withdraw closes a DRAFT of your own authorship;
     a PR out for review is not this lane's business."*
  5. Authorship pin, BOTH conditions: `deskkit.SameActor(pr.Author.Login, RoleAppLogin(mintedRole))`
     AND `pr.Author.ID == RoleBotIdentity(mintedRole).ID` (id must be nonzero — an unpinned roster
     id is a could-not-check refusal, never a login-only pass). Fails either → refused, naming the
     PR's actual author and the acting role, never silently trying the other.
  6. Comment (states `--because`, `--by` if present, and explicitly: *"no ruling artifact is cited
     — this is the item's own author withdrawing its own proposal, the same authority a human
     already has over their own pull request"*) → close (`state_reason` "not planned").
- `gateFor`/`authorize` (R-1) is NEVER called by this mode. This is load-bearing, not an oversight
  — see facts above — and Verify row 6 proves it with R-1 unsigned.
- Add `self-withdraw` to `modes()`/the dispatcher/the usage text; do NOT add it to `rowModes()`.

### 3. `verify-gate-refire` — verifier reopen+close on `verify-gate`-labelled issues
```
deskclose verify-gate-refire -R <owner/repo> <N> --reason <text>
```
- Role gate: `mintedRole == "verifier"` (via `RoleAppLogin("verifier")`, same could-not-check /
  refused / accepted three-way shape `resolveCaller` already uses, `superseded.go:99-137`, but
  keyed on ONE role, not two — any other resolved role, including `roleWorker`/`roleReviewer`, is
  refused by name).
- Label gate: the item must carry `deskkit.VerifyGateLabel` (`"verify-gate"`) — absent is refused:
  *"verify-gate-refire is not a general reopen tool; it acts only on issues already carrying
  verify-gate."*
- State gate: the item must currently be CLOSED — an already-open item has nothing to re-fire
  (idempotent no-op, not a refusal: a retried cycle should not fail on the second call).
- `--reason` is mandatory free text, echoed into both the reopen comment and the re-close comment,
  so the audit trail states why THIS cycle ran without depending on the reader inferring it from
  context.
- Action, in order: `ReopenIssue` → `postComment` (states the reason, the acting verifier login,
  and explicitly: *"this reopen+close is a verify-gate re-fire cycle, not the human sign-off — only
  an allowlisted human's own close advances this brief to done; a bot's close of a verify-gate
  issue is unconditionally reopened by verify-gate-close.yml"*) → `closeItem` with NO state reason
  (mirrors `closeItem`'s existing `isPR` carve-out, `github.go:186-189` — an issue could still
  carry one, but this cycle states no disposition of its own, only that the marker needed to
  re-fire).
- `gateFor`/`authorize` (R-1) is NEVER called by this mode either, for the same structural reason
  as lane (a): a `verify-gate` card is a machine-filed process artifact, not another party's item
  whose retirement needs a human ruling — and the close leg cannot complete the human sign-off
  regardless of what deskclose decides, because `verify-gate-close.yml` decides that
  independently. Verify row 10 proves R-1-unsigned does not block this mode; verify row 8 proves
  the server-side guard is what actually keeps the sign-off human-only, by reading the workflow's
  own condition rather than by trusting this brief's prose.
- Add `verify-gate-refire` to `modes()`/the dispatcher/the usage text; do NOT add it to
  `rowModes()`.
- Add a `reopenItem` helper beside `closeItem` in `github.go` (one caller: this mode). Update the
  package doc's *"no merge verb, no reopen verb and no edit verb"* line
  (`github.go:11-13`) to state the one narrow exception and why it does not open a general
  capability: the reopen has exactly one caller, is always followed by a close in the same
  invocation, and is role+label scoped to a surface the desk cannot unilaterally complete a
  sign-off on regardless.

### 4. Document `manifest` as the sanctioned human-ruled BATCH lane
No behavior changes; `authorizeManifest`, `Digest()` and the row grammar are untouched.
- Add one sentence to the `manifest` line of `main.go`'s `usage` const naming it explicitly: *"the
  documented human-ruled BATCH lane — many items, one recorded ruling, one digest-bound
  authorization."*
- In this brief's own prose (this file) and, if the implementer judges it useful, a short addition
  to `docs/streams/forge-neutral/README.md` or a sibling doc: a GENERIC worked shape (no repo or
  incident names) —

  > A human ruling retires N stale-or-duplicate items in one sitting (a naming migration is
  > superseded by its final PR; a batch of watch-and-reject entries expires together). The human
  > states the ruling once, in a single forge comment, and that SAME comment becomes the
  > manifest's `authorized-by:` — its permalink names the ruling, and `deskclose manifest`'s own
  > digest check (`Digest()` over issue/mode/target/mined, `manifest.go:45-51`) binds it to
  > exactly the row set the human saw. There is no second "ruling URL" field to add: the
  > authorizing comment already IS the ruling's own artifact when the human writes it as one, and
  > `authorizeManifest` already refuses a batch whose digest does not match what that comment
  > carries — a row added, retargeted or re-moded after the human looked invalidates the
  > authorization outright (`authority.go:245-250`).
- No frontmatter change to this brief is warranted for (c) alone: the manifest's existing
  ruling-URL/digest requirement is the control, unchanged, and documenting an existing control
  introduces no new risk to gate.

## Verify (executable — no prose-only DoD items)

This brief follows brief-13's `Class`-column convention (statusgen v1.0.3 mistake-proofing/03):
`+dereference` resolves a claim rather than counting its presence; `+flow` exercises a
cross-component path end to end; `+mutation` proves a control reddens when broken. These names
below are this brief's planned test deliverables, created by the implementer:
`TestSelfWithdrawSucceedsOnOwnDraft` (planned),
`TestSelfWithdrawRefusesNonAuthor` (planned), `TestSelfWithdrawRefusesNonDraft` (planned),
`TestSelfWithdrawRefusesDecisionLabelled` (planned), `TestSelfWithdrawIDPinRejectsLoginOnlyMatch` (planned),
`TestSelfWithdrawIgnoresUnsignedRuling` (planned), `TestVerifyGateRefireSucceedsAsVerifier` (planned),
`TestVerifyGateRefireRefusesNonVerifier` (planned), `TestVerifyGateRefireRefusesUnlabelledItem` (planned),
`TestVerifyGateRefireIgnoresUnsignedRuling` (planned), `TestReopenIssueOpBothBackends` (planned).

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd tools/desk && go build ./cmd/deskclose ./internal/deskkit && go test -count=1 -timeout 5m ./cmd/deskclose ./internal/deskkit` | Exit 0; the command and its forge/read support package build and pass their suites. |
| 2 | check:ci | `o=$(mktemp) && cd tools/desk && GOWORK=off go test ./cmd/deskclose/... -count=1 -v > "$o" 2>&1; s=$?; grep -e "^ok" -e FAIL "$o"; test $s -eq 0 && grep -q -F -e "--- PASS: TestSelfWithdrawSucceedsOnOwnDraft (" "$o" && grep -q -F -e "--- PASS: TestVerifyGateRefireSucceedsAsVerifier (" "$o"` | exit 0; the suite passes and both new modes have a passing test. Claim, as first written: `duplicate`/`superseded`/`review-request`/`manifest` unmodified AND green alongside the two new modes |
| 3 | check:ci +flow | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestSelfWithdrawSucceedsOnOwnDraft[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: the authoring App closes its own draft PR (`--because abandoned`, and separately `--because superseded --by <ref>`); asserts exactly one `PostComment` then one `CloseIssue`, zero calls against any OTHER item |
| 4 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestSelfWithdrawRefusesNonAuthor[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: **negative path**: the same PR, a DIFFERENT minted role attempting self-withdraw → refused, ZERO forge writes (recording fake shows no `PostComment`/`CloseIssue`/`ReopenIssue` calls) |
| 5 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestSelfWithdrawRefusesNonDraft[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: **negative path**: the authoring App's OWN pull request, `Draft: false` → refused, zero writes |
| 6 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestSelfWithdrawRefusesDecisionLabelled[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: **negative path**: the authoring App's own draft, but carrying `needs-decision` → refused by the SAME `refuseDecisionItem` every other mode uses, before the authorship check runs |
| 7 | check:ci +dereference | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestSelfWithdrawIDPinRejectsLoginOnlyMatch[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: **negative path**: `pr.Author.Login` matches `RoleAppLogin(mintedRole)` but `pr.Author.ID` does NOT match the roster's pinned bot id (or the roster id is 0/unpinned) → refused. Proves the pin is login-AND-id, not login-only — the exact shape `IsBlessAuthorityIDStrict` already enforces for the human blessing authority, mirrored here for the App's own identity |
| 8 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestSelfWithdrawIgnoresUnsignedRuling[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: **negative-path-of-a-different-kind**: with R-1 UNSIGNED (or the rulings file absent), a genuine self-withdraw on the author's own draft still SUCCEEDS — proving `gateFor`/`authorize` is never called by this mode, structurally, not by accident |
| 9 | check:ci +flow | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestVerifyGateRefireSucceedsAsVerifier[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: a `verifier`-role session, a CLOSED item carrying `verify-gate`: asserts `ReopenIssue` then `PostComment` then `CloseIssue`, in that order, on the SAME item number, with `--reason` present in both comment bodies |
| 10 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestVerifyGateRefireRefusesNonVerifier[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: **negative path**: `mintedRole` = `worker` or `reviewer` (or unresolved) on the same item → refused / could-not-check per role; zero `ReopenIssue`/`CloseIssue` calls |
| 11 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestVerifyGateRefireRefusesUnlabelledItem[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: **negative path**: a verifier session, a closed item WITHOUT `verify-gate` → refused naming the missing label; zero writes |
| 12 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestVerifyGateRefireIgnoresUnsignedRuling[A-Za-z0-9_]* ' "$o"` | exit 0 — claim, as first written: with R-1 UNSIGNED, a genuine verifier re-fire on a verify-gate-labelled closed item still SUCCEEDS — `gateFor` is never called by this mode either |
| 13 | check | `git merge-base --is-ancestor 5f906464ad7e37de2e7e861367fb374cb5214dc6 HEAD && test "$(git diff --name-only 5f906464ad7e37de2e7e861367fb374cb5214dc6^1 5f906464ad7e37de2e7e861367fb374cb5214dc6 -- .github/workflows \| wc -l)" -eq 0 && git diff --name-only 5f906464ad7e37de2e7e861367fb374cb5214dc6^1 5f906464ad7e37de2e7e861367fb374cb5214dc6 \| grep -x tools/desk/cmd/deskclose/lanes.go && test "$(grep -cE -e "sender[.]type" -e "gh issue reopen" .github/workflows/verify-gate-close.yml)" -ge 2` | exit 0; no workflow changed by the delivery and the guard lines are present. Claim, as first written: 2 or more — the independent server-side guard this brief's gate-why depends on is present and UNCHANGED (this row also serves as the "did not touch `.github/workflows/*`" spot-check; the full check is `git diff origin/main -- .github/workflows` being empty) |
| 14 | check:ci +dereference | `o=$(mktemp) && cd tools/desk && GOWORK=off go test -count=1 -v -run '^(TestForgeGithubGolden\|TestForgeGitlabCoverage\|TestForgeGitlabGolden\|TestReopenIssueOpBothBackends)$' ./internal/deskkit/ > "$o" 2>&1; s=$?; grep -e '^ok' -e FAIL -e '^--- ' "$o"; test $s -eq 0 && grep -q -F -e "--- PASS: TestForgeGitlabCoverage (" "$o" && grep -q -F -e "--- PASS: TestForgeGithubGolden/reopen_issue (" "$o" && grep -q -F -e "--- PASS: TestForgeGitlabGolden/reopen_issue (" "$o" && grep -q -F -e "--- PASS: TestReopenIssueOpBothBackends (" "$o"` | exit 0; each named test and golden case reports PASS. Claim, as first written: on every chained command — `ReopenIssue` pinned on both backends' wire and reconciled against inventory row 38; no generic/passthrough method added (`TestForgeNoPassthrough` implicitly covered by the golden/coverage run) |
| 15 | check | `m=tools/desk/cmd/deskclose/main.go; i=docs/streams/forge-gitlab/inventory.md; grep -c -e self-withdraw $m && grep -c -e verify-gate-refire $m && grep -c -e ReopenIssue $i` | exit 0 — claim, as first written: each grep's total across both files 1 or more — both new modes are named in the usage text and (for the op they introduce) the inventory |
| 16 | check +mutation | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -C tools/desk -v -count=1 -timeout 5m -run '^TestSelfWithdrawIDPinRejectsLoginOnlyMatch$' ./cmd/deskclose > "$o" && grep -F -- '--- PASS: TestSelfWithdrawIDPinRejectsLoginOnlyMatch ' "$o")` | exit 0 on the unmutated tree. **Mutation for the self-withdraw authorship pin:** in the id-comparison this brief adds (the line comparing `pr.Author.ID` against the roster's pinned bot id), disable the id half — change it to always pass (e.g. `id == id \|\| true`-shaped) — and re-run the command: exit **1** on the mutant, `TestSelfWithdrawIDPinRejectsLoginOnlyMatch` fails (a login-only match now closes a draft it did not author). Restore and re-run: exit 0. Proves the id half of the pin is a LIVE control, not a comment |
| 17 | check:ci +dereference | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d/c" && git -C "$d/c" checkout -q --detach 5f906464ad7e37de2e7e861367fb374cb5214dc6 && { statusgen --root "$d/c" --consumers --brief forge-neutral/16 --base d97abb672~1 > "$d/o" 2>&1; s=$?; } && grep -e '^summary' -e DISPROVED "$d/o"; test $s -eq 0 && grep -q -e '^summary: 4 corroborated, 0 disproved, 1 unchecked' "$d/o" && git diff --name-only 5f906464ad7e37de2e7e861367fb374cb5214dc6^1 5f906464ad7e37de2e7e861367fb374cb5214dc6 \| grep -x tools/desk/cmd/deskclose/lanes.go` | exit 0 — claim, as first written: summary `4 corroborated, 0 disproved, 1 unchecked` — every `consumers:` routing claim is judged against this brief's own implementation diff (the authoring merge's parent to the implementation merge), pinned in a throwaway clone so later changes on main cannot be read as this brief's. The one UNCHECKED entry is `.github/workflows/verify-gate-close.yml` (`out-of-scope`, a reviewer judgement; row 13 is its spot-check). Needs full history (not a shallow clone) |

## Acceptance amendment — 2026-12-25 (version 4)

Version 4 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 2 (Command+Expect).** It never checked that the two new modes are in the suite; it now requires their tests to pass along with the whole suite.
- **Row 3 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 4 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 5 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 6 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 7 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 8 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 9 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 10 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 11 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 12 (Command+Expect).** The test runner exits 0 even when no such test exists; the row now requires the named test to report PASS.
- **Row 13 (Command+Expect).** A count in a file nobody changed says nothing about this change; it now checks that the delivery leaves the workflows alone while adding the new modes, and that the server-side guard is still there.
- **Row 14 (Command+Expect).** It never checked that the new cases ran; it now requires the reopen test and the reopen golden case on both forges.
- **Row 15 (Command+Expect).** It printed counts nobody compared; it now requires both modes in the usage text and the new operation in the inventory.
- **Row 17 (Command+Expect).** Its totals were only in prose; the row now requires them (4 confirmed, none disproved, 1 left to a reviewer) and requires that the delivery itself changed the lanes file.

## Pre-mortem → detection map

| Failure mode of the work | Caught by |
|---|---|
| Self-withdraw closes a draft it did not author (login rendering collision, or the id check is dropped) | rows 4, 7, 16 |
| Self-withdraw fires on a non-draft PR, becoming a general self-close tool | row 5 |
| Self-withdraw skips the decision-label refusal because it is a new code path that forgot to call `refuseDecisionItem` | row 6 |
| Self-withdraw is wired through `applyClose`/`verifyLane` after all, silently requiring a `deskdisposition` record that has no business gating an author's own withdrawal | row 3 (asserts the ONLY two writes are the comment and the close — a `requireTerminalDisposition` call would surface as an extra read/refusal in the recording fake) |
| Self-withdraw or verify-gate-refire accidentally calls `gateFor`, so an unsigned R-1 blocks a lane that was never supposed to depend on it | rows 8, 12 |
| Verify-gate-refire runs under a non-verifier role because the role check falls through to a default-accept | row 10 |
| Verify-gate-refire acts on an issue with no `verify-gate` label, becoming the general reopen tool `github.go`'s doc comment says does not exist | row 11 |
| The reopen+close ORDER is wrong (close before reopen, or the two race) | row 9 asserts the exact call ORDER on a recording fake |
| This brief edits `.github/workflows/verify-gate-close.yml` to "help," quietly invalidating its own gate-why | row 13 + the Ground Rule forbidding the touch |
| `ReopenIssue` is added as a generic passthrough or grows a caller-supplied endpoint | row 14 (`TestForgeNoPassthrough` via the golden/coverage run) |
| The new modes leak into `rowModes()`, so a manifest row could invoke a self-withdraw or a verify-gate-refire under a human ruling that never named either as a granted lane | **no row** — structural: `rowModes()`'s literal (`verbs.go:33`) is reviewed by inspection; `parseManifest`'s row-mode validator already refuses any mode not in that list, so an omission here is a refusal, never a silent grant |
| Lane (c)'s documentation overstates what `manifest` does — implies a NEW ruling-URL field exists when none was added | **no row** — review-only: the Review gate reads the added prose against `authority.go:254-276` unchanged |

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->
### Non-implementer verifier run — 2026-09-17 sonnet-5-verifier (verify-desk dispatch) — **VERIFY: PARTIAL (16/17 PASS)** — HELD at `implemented`

Runner ≠ implementer. Own detached temp worktree off `medici-finance/assay` origin/main at `c67cc371f165a7b63e8b0a26d0a5afa40a95556b`. Implementation landed via PR #1172; the brief itself was authored separately in PR #996 — no Evidence was ever appended.

| # | Command | Expect | Observed | Date | Runner |
|---|---|---|---|---|---|
| 1 | `go build ./... && go test ./...` | exit 0 | exit 0, full suite green | 2026-09-17 | sonnet-5-verifier |
| 2 | `go test ./cmd/deskclose/... -count=1` | exit 0, existing modes unmodified+green | exit 0 | 2026-09-17 | sonnet-5-verifier |
| 3 | `TestSelfWithdrawSucceedsOnOwnDraft -v` | exit 0, exactly 1 comment+1 close | exit 0, all 5 subtests PASS | 2026-09-17 | sonnet-5-verifier |
| 4 | `TestSelfWithdrawRefusesNonAuthor -v` | negative, zero writes | exit 0 PASS | 2026-09-17 | sonnet-5-verifier |
| 5 | `TestSelfWithdrawRefusesNonDraft -v` | negative, zero writes | exit 0 PASS | 2026-09-17 | sonnet-5-verifier |
| 6 | `TestSelfWithdrawRefusesDecisionLabelled -v` | negative, refuses before authorship check | exit 0 PASS — confirmed in source: `refuseDecisionItem` at `lanes.go:208` runs before the draft gate (`:212`) and authorship pin (`:221-248`) | 2026-09-17 | sonnet-5-verifier |
| 7 | `TestSelfWithdrawIDPinRejectsLoginOnlyMatch -v` | negative, login match/id mismatch refused | exit 0 PASS | 2026-09-17 | sonnet-5-verifier |
| 8 | `TestSelfWithdrawIgnoresUnsignedRuling -v` | R-1 unsigned still succeeds | exit 0 PASS | 2026-09-17 | sonnet-5-verifier |
| 9 | `TestVerifyGateRefireSucceedsAsVerifier -v` | Reopen→Comment→Close order | exit 0 PASS | 2026-09-17 | sonnet-5-verifier |
| 10 | `TestVerifyGateRefireRefusesNonVerifier -v` | negative | exit 0 PASS | 2026-09-17 | sonnet-5-verifier |
| 11 | `TestVerifyGateRefireRefusesUnlabelledItem -v` | negative | exit 0 PASS | 2026-09-17 | sonnet-5-verifier |
| 12 | `TestVerifyGateRefireIgnoresUnsignedRuling -v` | R-1 unsigned still succeeds | exit 0 PASS | 2026-09-17 | sonnet-5-verifier |
| 13 | grep guard present ≥2, workflows diff empty | both hold | grep count `4`; `git diff origin/main -- .github/workflows` = 0 lines (byte-empty) | 2026-09-17 | sonnet-5-verifier |
| 14 | `TestReopenIssueOpBothBackends` + golden/coverage chain | exit 0 all | exit 0 all 4 — `ReopenIssue` pinned both backends, inventory row 38/op 46 | 2026-09-17 | sonnet-5-verifier |
| 15 | grep mode names in inventory.md + main.go | each ≥1 | `self-withdraw` total 2, `verify-gate-refire` total 5 | 2026-09-17 | sonnet-5-verifier |
| 16 | mutation: disable id-half of the identity pin, re-run, restore | mutant exit 1 (only the id-pin test fails); restored exit 0 | mutant (`lanes.go:239`): exit 1, only `TestSelfWithdrawIDPinRejectsLoginOnlyMatch` failed, every other self-withdraw test still PASS; restored exit 0, all PASS | 2026-09-17 | sonnet-5-verifier |
| 17 | `statusgen --root . --consumers --brief forge-neutral/16` | exit 0 | **EXPLICITLY UNRUN (exit 2)** — same structural class already filed as `medici-finance/assay#1281`: brief authored in PR #996, implemented separately in PR #1172; no single diff ever contains both the brief file and its consumers' targets, regardless of which commit is used as base (tried the implementation commit's own parent too — still fails). Not re-filed | 2026-09-17 | sonnet-5-verifier |

**RISK-VALUE: DERIVED — read from shipped source, file:line, not from the brief's prose:**
- Identity pin, both halves confirmed live: login half `deskkit.SameActor(pr.Author.Login, self.login)` @ `lanes.go:229`; id half `pr.Author.ID != self.id` @ `lanes.go:239` (id sourced via `RoleBotIdentity`; unpinned/0 id is itself a refusal at `lanes.go:159-166`). Row 16's mutation proves the id half is live, not decorative.
- `refuseDecisionItem` (`lanes.go:208`) runs after the read/idempotent-closed checks but strictly before the draft gate (`:212`) and authorship pin (`:221-248`).
- Verifier role-check `resolveVerifier` (`lanes.go:336-352`) refuses any `mintedRole != roleVerifier` by name, no default-accept arm.
- `gateFor`/`authorize` call-graph grepped directly: call sites exist only at `manifest.go:243`, `verbs.go:222,282`, `superseded.go:427`; `lanes.go` (both new lanes) has ZERO calls to either — confirmed structurally, not inferred from the unsigned-ruling tests passing.
- Both new modes registered in `modes()` (`verbs.go:25-26`) and the dispatcher (`main.go:181,183`); correctly ABSENT from `rowModes()` (`verbs.go:36`, still only `duplicate`/`superseded`/`review-request`) — a manifest row cannot invoke either new lane.

**VERIFY: PARTIAL** — 16/17 rows PASS with real, independently-run evidence including the load-bearing mutation proof for the security-critical id pin. Row 17 is the same structural gap as #1281 — held at `implemented` pending that row's resolution, not a defect in the shipped lanes.

### Non-implementer verifier run — VERIFY: BLOCKED — 3/17 pass, 14 could-not-check, 0 fail — 2026-09-23 claude-opus-4-8-verifier

Runner is not the implementer. Own detached temp worktree cut off origin/main at merged head
b3fe2a1c7900f5b2cf9c5da6364fd598a64f609f. Fresh classification pass. Toolchain: go1.26.5
darwin/arm64, statusgen v1.0.26. Every row the brief's `## Verify` table classes `check:ci`
(rows 1-12, 14 and 17) is COULD-NOT-CHECK on this darwin desk: the hermetic `statusgen verifyrun`
witness needs a Linux `unshare --net` sandbox (#1491), so each go-test row's direct run is recorded
supporting-only, never as a pass; row 17 is also the merged-tree consumers could-not-check. The
three clean passes are the plain `check` rows: 13, 15 and 16 (the muhar mutation harness). Where a
Command cell shortens a 32+ character test name to a `.*` `-run` regex, the Observed cell discloses
`go test -list '<regex>'` selecting exactly that one test.

| # | Command | Expected | Observed (exit + key output) | Date | Runner |
|---|---|---|---|---|---|
| 1 | cd tools/desk && go build ./... && go test ./... | exit 0 | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0. First parallel run showed one flaky failure in internal/loopengine (its liveness/retry tests, "git ls-remote: network unreachable" under parallel load); loopengine re-run in isolation exit 0 (ok), and a clean full-suite re-run exit 0 (all packages ok/cached). Not brief-16 code. | 2026-09-23 | claude-opus-4-8-verifier |
| 2 | cd tools/desk && go test ./cmd/deskclose/... -count=1 | exit 0; existing modes unmodified+green | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; ok deskclose 77.5s | 2026-09-23 | claude-opus-4-8-verifier |
| 3 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestSelfWithdrawSucceeds.*OwnDraft' -count=1 -v | exit 0; exactly 1 comment + 1 close, zero calls on other items | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS; 5 subtests PASS (abandoned; superseded --by; superseded --by typed change; already-closed no-op; dry-run writes nothing) `go test -list 'TestSelfWithdrawSucceeds.*OwnDraft'` selects exactly one test, the brief's row 3 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 4 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestSelfWithdrawRefusesNon.*Author' -count=1 -v | negative; zero forge writes | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS (subtest: id matches, login does not) `go test -list 'TestSelfWithdrawRefusesNon.*Author'` selects exactly one test, the brief's row 4 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 5 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v | negative; zero writes | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS | 2026-09-23 | claude-opus-4-8-verifier |
| 6 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestSelfWithdrawRefuses.*Labelled' -count=1 -v | negative; refuses before authorship check | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS (refuseDecisionItem at lanes.go:208 runs before the draft gate :212 and authorship pin :229/:239) `go test -list 'TestSelfWithdrawRefuses.*Labelled'` selects exactly one test, the brief's row 6 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 7 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestSelfWithdrawIDPin.*' -count=1 -v | negative; login match / id mismatch refused | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS; 2 subtests PASS (login matches, id does not; roster pins no id for the role) `go test -list 'TestSelfWithdrawIDPin.*'` selects exactly one test, the brief's row 7 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 8 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestSelfWithdrawIgnores.*' -count=1 -v | R-1 unsigned still succeeds | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS `go test -list 'TestSelfWithdrawIgnores.*'` selects exactly one test, the brief's row 8 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 9 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestVerifyGateRefireSucceeds.*' -count=1 -v | exit 0; Reopen then Comment then Close on same item, reason in both bodies | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS; subtests PASS (already-open no-op; dry-run writes nothing) `go test -list 'TestVerifyGateRefireSucceeds.*'` selects exactly one test, the brief's row 9 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 10 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestVerifyGateRefireRefusesNon.*' -count=1 -v | negative per role; zero reopen/close | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS; 4 subtests PASS (worker; reviewer; desk/neither; unresolved) `go test -list 'TestVerifyGateRefireRefusesNon.*'` selects exactly one test, the brief's row 10 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 11 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestVerifyGateRefireRefuses.*Item' -count=1 -v | negative naming missing label; zero writes | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS; 4 subtests PASS (closed PR is not a card; stated change kind refused pre-flight; decision-labelled card refused; --reason mandatory) `go test -list 'TestVerifyGateRefireRefuses.*Item'` selects exactly one test, the brief's row 11 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 12 | cd tools/desk && go test ./cmd/deskclose/... -run 'TestVerifyGateRefireIgnores.*' -count=1 -v | R-1 unsigned still succeeds | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0; --- PASS `go test -list 'TestVerifyGateRefireIgnores.*'` selects exactly one test, the brief's row 12 test (the literal name is a 32+ character run). | 2026-09-23 | claude-opus-4-8-verifier |
| 13 | grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml | ≥ 2 | PASS — grep count 4 (≥ 2); and git diff origin/main -- .github/workflows = 0 lines (byte-empty), the workflows untouched | 2026-09-23 | claude-opus-4-8-verifier |
| 14 | cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && (go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1) && (go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1) && (go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1) | exit 0 on every chained command | COULD-NOT-CHECK — hermetic witness owed (darwin); direct run (supporting only): exit 0 all four: TestReopenIssueOpBothBackends --- PASS; GithubGolden ok; GitlabGolden ok; GitlabCoverage ok | 2026-09-23 | claude-opus-4-8-verifier |
| 15 | grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go | each total across both files >= 1 | PASS — self-withdraw total 2 (inventory 0 + main.go 2); verify-gate-refire total 5 (inventory 3 + main.go 2) | 2026-09-23 | claude-opus-4-8-verifier |
| 16 | cd tools/desk && go run ./cmd/muhar -spec cmd/deskclose/mutations.json -shard 15/30 | mutant reddens the suite (only the id-pin test); restored green | PASS — CAUGHT via the in-repo sanctioned mutation harness (muhar applies the identical "ID half of the authorship pin is disabled" mutation from the spec, runs the suite, auto-restores): "Harness healthy: baseline GREEN, positive control CAUGHT"; "CAUGHT self-withdraw: the ID half of the authorship pin is disabled"; Totals 1 caught, 0 NOT CAUGHT. (Direct in-place source edit was refused by this session's client-side security classifier; the sanctioned harness discharges the identical mutation and restores automatically.) | 2026-09-23 | claude-opus-4-8-verifier |
| 17 | statusgen --root . --consumers --brief forge-neutral/16 | exit 0 — consumers routing claims corroborated | COULD-NOT-CHECK — exit 2: "assay:assay:forge-neutral:16 is not in the diff against merged main, so this run carries no evidence about its claims — no entry corroborated and none disproved." Structural: the brief was authored in one PR and implemented in another, so no single diff carries both the brief and its consumer targets. Same class already filed as #1281. Non-decisive metadata corroboration; not a defect in the shipped lanes. | 2026-09-23 | claude-opus-4-8-verifier |

RISK-VALUE: DERIVED — self-withdraw authorship id pin: pr.Author.ID == self.id (self.id = the acting role's roster-pinned bot id via RoleBotIdentity(mintedRole)) at tools/desk/cmd/deskclose/lanes.go:239, paired with the login match SameActor(pr.Author.Login, self.login) at lanes.go:229 and the unpinned-id refusal (ident.ID == 0) at lanes.go:160. Right value: identity must match on the unspoofable numeric id, not login alone — login alone is the same-named-account shape the id exists to defeat, the exact pin the human blessing authority already uses (IsBlessAuthorityIDStrict). Proven a LIVE control by row 7 (login-match/id-mismatch and unpinned-id both refused) and row 16 (disabling the id half is CAUGHT — the suite reddens, then restores).

RISK-VALUE: N/A (numeric constants) — enumeration over the full diff scope (self-withdraw + verify-gate-refire lanes, ReopenIssue, the mode registrations, the manifest doc) found NO numeric risk-bearing literal (no threshold, bound, tolerance, ratio, timeout, or limit). Every risk-bearing value this diff introduces is an IDENTITY/AUTHORITY binding, not a magnitude: the role gate mintedRole != roleVerifier (roleVerifier = "verifier", lanes.go:48) at lanes.go:345; the label gate VerifyGateLabel = "verify-gate" (internal/deskkit/trust.go:158) at lanes.go:412; the authorship id/login pin above; and the close state-reason string ("not planned" for self-withdraw; none for verify-gate-refire). The top-ranked binding is derived above; the role and label gates rank lower (a wrong role/label binding is a reversible edit, and lane b's close is independently reopened server-side by the untouched verify-gate close workflow — row 13). rowModes() at verbs.go:36 is still {duplicate, superseded, review-request}, so neither new lane can be invoked from a manifest row.

Row 16 (a plain `check +mutation` row) passes: the direct source edit was refused by the session's permission layer, so the identical mutation ran via the repo's muhar harness (caught, restored). Rows 1-12 and 14 are check:ci could-not-check (Linux hermetic witness owed, #1491); row 17 is the merged-tree consumers could-not-check (#1281). Clean passes: rows 13, 15, 16.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:7de1555df0c2 | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 16 | `pr.Author.ID` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:a03206a66a1a | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 17 | `statusgen --root . --consumers --brief forge-neutral/16` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |

**Non-implementer verifier run — 2026-09-27 claude-opus-5-5-verifier — notes under the witness table above.** Runner is not the implementer. Own detached temp worktree cut off origin/main at merged head b227b40768db (equal to the live remote main head at run time). Toolchain: host go1.27.1 darwin/arm64 (CI pins Go 1.25.0), statusgen v1.0.27. Implementation landed via PR #1172 (brief authored in PR #996).

What changed since the 2026-09-23 run: nothing in the brief-16 surface. No commit since that run touches the deskclose lanes, the ReopenIssue seam ops, the inventory row, or the verify-gate close workflow; one new mode (`triage`) joined `modes()` and is also absent from `rowModes()`. Both blockers are still open: #1491 (no Linux network-off witness on this darwin desk) and #1281 (the consumers row cannot corroborate a brief whose authoring PR and implementation PR never share a diff).

Per-row key output (direct runs are supporting evidence only for check:ci rows; the witness above is the record):
- Row 1 — direct literal run exit 1 under host go1.27.1: three failures, none in brief-16 code. `cmd/commsloop` TestRunDoesNotBusySpinOnEmptyQueue ("did not stop within deadline") and `internal/loopengine` TestDrain ("max concurrency observed 1") both pass when re-run alone (load flakes under full-suite parallelism). `internal/avatar` TestGolden20px ("generated strip differs from the golden") fails every time on go1.27.1 and passes under go1.26.5 and under the CI-pinned go1.25.0, so it is toolchain drift, not a regression. Full re-run under GOTOOLCHAIN=go1.26.5 with -p 4: exit 0, 85 packages ok.
- Row 2 — direct run exit 0; deskclose package ok (96.5s).
- Rows 3-12 — direct run of each literal `-run` name: every one exit 0, 0 FAIL. Subtest PASS counts: row 3: 6, row 4: 2, row 5: 1, row 6: 1, row 7: 3, row 8: 1, row 9: 3, row 10: 5, row 11: 5, row 12: 1.
- Row 13 — witness pass; grep count 4 (≥ 2); the workflows diff against origin/main is 0 bytes.
- Row 14 — direct run exit 0 on all four chained commands; TestReopenIssueOpBothBackends github and gitlab subtests PASS; inventory row for op 46 `ReopenIssue` present.
- Row 15 — witness pass; self-withdraw total 2 (inventory 0, main.go 2); verify-gate-refire total 5 (inventory 3, main.go 2).
- Row 16 — the witness reads this prose-shaped row's Command cell as its first code span and gets exit 127 (a check-definition shape, not a defect). The mutation was run DIRECTLY as written, in this run's own worktree: the lanes.go line 239 id comparison was changed to `if false && pr.Author.ID != self.id {`, then `go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` gave exit 1, and the only failure was TestSelfWithdrawIDPinRejectsLoginOnlyMatch (subtest "login matches, id does not"). All 18 other self-withdraw test/subtest results still PASS. After restoring with a path-specific checkout, the diff is empty and the re-run exits 0. PASS.
- Row 17 — direct run exit 2: "COULD-NOT-CHECK: assay:assay:forge-neutral:16 is not in the diff against b227b40768db…". Same structural class as #1281, which is still open.

Risk-bearing value enumeration (diff scope: the self-withdraw and verify-gate-refire lanes, ReopenIssue on both backends, mode registration, manifest usage text):
- `pr.Author.ID != self.id` @ tools/desk/cmd/deskclose/lanes.go:239 — authorship id pin (identity binding)
- `deskkit.SameActor(pr.Author.Login, self.login)` @ tools/desk/cmd/deskclose/lanes.go:229 — authorship login pin
- `ident.ID == 0` @ tools/desk/cmd/deskclose/lanes.go:160 — an unpinned roster id is refused
- `roleVerifier = "verifier"` @ tools/desk/cmd/deskclose/lanes.go:48, gated at lanes.go:345 (`mintedRole != roleVerifier`)
- `VerifyGateLabel = "verify-gate"` @ tools/desk/internal/deskkit/trust.go:158, gated at lanes.go:412
- `reasonNotPlanned = "not_planned"` @ tools/desk/cmd/deskclose/verbs.go:41, the self-withdraw close reason (lanes.go:272); verify-gate-refire closes with an empty reason (lanes.go:457)
- `rowModes() = {duplicate, superseded, review-request}` @ tools/desk/cmd/deskclose/verbs.go:36, which leaves both new modes out of manifest rows
- No numeric threshold, bound, tolerance, ratio, timeout or limit was introduced.

Ranked by irreversibility: the id pin ranks first, because a wrong pin lets an App close a draft it did not author. A close can be undone by a reopen, but the lane's whole trust claim rests on this pin. The login pin and unpinned-id refusal rank next. The role and label gates rank lower, since the untouched server-side verify-gate close workflow independently reopens a bot close (row 13). The state-reason string and the rowModes literal rank last (reversible by an edit).

RISK-VALUE: DERIVED — `pr.Author.ID != self.id` @ tools/desk/cmd/deskclose/lanes.go:239 — the numeric user id is the one field a same-named or re-registered account cannot reproduce, so authorship must match on the roster-pinned id and not on login alone. This is the same login-and-id shape `IsBlessAuthorityIDStrict` enforces for the human blessing authority. Paired with the login match at lanes.go:229 and the unpinned-id refusal at lanes.go:160, it is proven live by row 16: the mutant reddens exactly the id-pin test.
RISK-VALUE: DERIVED — `roleVerifier = "verifier"` @ tools/desk/cmd/deskclose/lanes.go:48 — it must equal the role the loop-to-role table binds a verify-desk session to (`"verify-desk": "verifier"` @ tools/desk/internal/deskkit/roletoken.go:45), or the lane would either never run or run under a different loop's identity. The two literals match.
RISK-VALUE: DERIVED — `VerifyGateLabel = "verify-gate"` @ tools/desk/internal/deskkit/trust.go:158 — it must be the same label string the server-side close guard's `if:` keys on (`contains(github.event.issue.labels.*.name, 'verify-gate')` in the verify-gate close workflow), so the desk lane and the independent guard fire on exactly the same issues. The two strings match.

Observations (not brief-16 defects): (1) The avatar 20px golden test breaks on Go 1.27; a future CI Go bump will redden it. (2) A commsloop sweep test in the full suite shells out to the real `deskfile` on PATH and nearly filed a live issue. It was stopped only by a flag mismatch ("flag provided but not defined: -repo"). The test also leaves an untracked `mailbox/` directory under the commsloop package dir. This is a test-hermeticity hazard, and the `--repo` flag in the sweep filer may not match the deskfile verb's flag surface.

VERIFY: BLOCKED — 3/17 witness-clean (rows 13, 15, and row 16 by direct mutation run), 0 fail, 14 could-not-check. Rows 1-12 and 14 need a Linux network-off witness (#1491); every one is green by direct run, except row 1, whose three unrelated failures are explained above. Row 17 is the structural consumers gap (#1281). Nothing here is a defect in the shipped lanes. Status stays at `implemented`.
### Verification — 2026-09-30 (assay-verifier-app[bot] @ b0088804294b (claude-opus-5-5) (on-behalf-of human:ian)) — 2026-09-30 claude-opus-5-5-verifier

Non-implementer verification on merged main b0088804294b8b68ad8d06f341e6f0fd9dd2637d, gate: model, all four risk answers no. First table: the `statusgen verifyrun` execution witness, landed verbatim; it ran on Linux (golang:1.25-bookworm pinned by digest, `--network none`, `unshare --net` available), statusgen built in-container from a clone pinned to this SHA. Second table: the hand run.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | fail exit=1 | sha256:4f693f7b6b86 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | fail exit=1 | sha256:df03e803bbb7 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 | sha256:508f1946e6fb | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 | sha256:b6b9ece7f2cd | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 | sha256:892ad3557870 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 | sha256:1bb1c0156c3a | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 | sha256:7a2cce322453 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 | sha256:e8e9da1d39b5 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 | sha256:9eed5c4ed03b | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 | sha256:2255758837f9 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 | sha256:11b932140fd6 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 | sha256:b5acb286e118 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:7de1555df0c2 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | fail exit=1 | sha256:fc6e00e24631 | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 16 | `pr.Author.ID` | could-not-run exit=- — prose-led-command: not executed; the first span pr.Author.ID is a code identifier, not a command. Mark the command with a cmd: code span | sha256: | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |
| 17 | `statusgen --root . --consumers --brief forge-neutral/16` | fail exit=2 | sha256:00b0b81435ea | 2026-09-30 | assay-verifier-app[bot] @ b0088804294b (on-behalf-of human:ian) (forge-identity) |

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | cd tools/desk && go build ./... && go test ./... | exit 0 | Literal run under host go1.27.1: exit 1. Three packages failed, none in brief-16 code: internal/avatar TestGolden20px (Go 1.27 image drift, known), cmd/cellctl TestBashQuoteMatchesBash (bash 3.2 from the restricted PATH), cmd/writeguard callout tests (5s callout timeout under full-suite load). Those three re-run alone under Go 1.25.0 with bash 5: exit 0. Full re-run with GOTOOLCHAIN=go1.25.0 and -count=1 -p 4: exit 0, 88 packages ok, 0 FAIL | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 2 | cd tools/desk && go test ./cmd/deskclose/... -count=1 | exit 0; existing modes unmodified and green | exit 0; ok deskclose. The implementation commit changed no existing test function; it only extended the shared stub (a reopen write filter, a verifier viewer mapping, one login constant) | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 3 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v | exit 0; one comment then one close, no other item touched | exit 0; --- PASS: TestSelfWithdrawSucceedsOnOwnDraft; 5 subtests PASS; 0 FAIL | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 4 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v | refused; zero forge writes | exit 0; --- PASS: TestSelfWithdrawRefusesNonAuthor; 1 subtest PASS; 0 FAIL | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 5 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v | refused; zero writes | exit 0; --- PASS: TestSelfWithdrawRefusesNonDraft; 0 FAIL | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 6 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v | refused by refuseDecisionItem before the authorship check | exit 0; --- PASS: TestSelfWithdrawRefusesDecisionLabelled; source order confirmed: refuseDecisionItem at lanes.go:208, draft gate :212, pin :229 and :239 | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 7 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v | login matches but id differs, or id unpinned: refused | exit 0; --- PASS: TestSelfWithdrawIDPinRejectsLoginOnlyMatch; 2 subtests PASS (login matches but id does not; roster pins no id) | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 8 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v | R-1 unsigned; still succeeds | exit 0; --- PASS: TestSelfWithdrawIgnoresUnsignedRuling. No gateFor or authorize call in lanes.go (call sites only in manifest.go, superseded.go, verbs.go) | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 9 | cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v | exit 0; ReopenIssue then PostComment then CloseIssue on the same item, reason stated | exit 0; --- PASS: TestVerifyGateRefireSucceedsAsVerifier; 2 subtests PASS. The test asserts writes = [reopen, comment, close] in that order, all on the card, a close with no state reason, and the reason stated at least twice in the one comment | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 10 | cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v | refused or could-not-check per role; zero reopen or close | exit 0; --- PASS: TestVerifyGateRefireRefusesNonVerifier; 4 subtests PASS | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 11 | cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v | refused, naming the missing label; zero writes | exit 0; --- PASS: TestVerifyGateRefireRefusesUnlabelledItem; 4 subtests PASS | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 12 | cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v | R-1 unsigned; still succeeds | exit 0; --- PASS: TestVerifyGateRefireIgnoresUnsignedRuling | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 13 | grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml | at least 2; workflows untouched | exit 0; count 4. git diff origin/main -- .github/workflows is 0 bytes. The implementation commit touches no .github path. The later separate PR #1181 changed this file only by additions; the sender-type allowlist guard is intact | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 14 | cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1 | exit 0 on every chained command | exit 0; TestReopenIssueOpBothBackends github and gitlab subtests PASS; GithubGolden ok; GitlabGolden ok; GitlabCoverage ok | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 15 | grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go | each total at least 1 | exit 0; self-withdraw total 2 (inventory 0, main.go 2); verify-gate-refire total 5 (inventory 3, main.go 2) | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 16 | Mutation as the row describes: lanes.go line 239 id comparison changed to 'if false && pr.Author.ID != self.id', then go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1; restore and re-run | mutant exit 1 (only the id-pin test fails); restored exit 0 | Mutant: exit 1; the only FAIL is TestSelfWithdrawIDPinRejectsLoginOnlyMatch (subtest: login matches, id does not); 18 other PASS lines. Restored by path-specific checkout: diff 0 bytes, re-run exit 0. Substance PASS by hand; the row as authored is not machine-runnable (see witness row 16) | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |
| 17 | statusgen --root . --consumers --brief forge-neutral/16 | exit 0; consumers claims corroborated | exit 2: COULD-NOT-CHECK, the brief is not in the diff against b0088804294b. The tool's own suggested procedure against the implementation commit's diff (base = its parent) also exits 2 with the same message. By hand, all five consumers claims hold: forge.go gains ReopenIssue, deskclose gains both modes, and inventory.md gains the ReopenIssue row (all in #1172); verify-gate-close.yml is untouched by #1172; brief-13's unblocks edge was added in #996. Same structural class as #1281 | 2026-09-30 | assay-verifier-app[bot] (claude-opus-5-5) @ b0088804294b (on-behalf-of human:ian) |

RISK-VALUE: DERIVED — pr.Author.ID != self.id @ tools/desk/cmd/deskclose/lanes.go:239 — the numeric user id is the one field a same-named or re-registered account cannot reproduce, so authorship must match the roster-pinned id, not the login alone. This is the login-and-id shape IsBlessAuthorityIDStrict enforces for the human blessing authority. It is paired with the login compare at :229 and the id-0 refusal at :160, and proven live by the row 16 mutant, which reddens exactly the id-pin test.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ tools/desk/cmd/deskclose/lanes.go:48 — it must equal the role the loop-to-role table binds a verify-desk session to (roletoken.go:45 "verify-desk": "verifier"), or the lane would never run or would run under another loop's identity. The two literals match.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ tools/desk/internal/deskkit/trust.go:298 — it must be the same string the server-side close guard keys on (verify-gate-close.yml line 57: contains(github.event.issue.labels.*.name, 'verify-gate')), so the desk lane and the independent guard fire on the same issues. The two strings match.

Notes:
- BLOCKED (check-definition), not a product failure. Hand rows 1-16 pass (row 1 under the CI-pinned go1.25.0; the host go1.27.1 run fails in three packages outside this brief). The Linux witness passes rows 3-13 and 15; rows 1, 2 and 14 fail only on known witness-sandbox limits (loopback down, #1925; the image's git 2.39, #1926). Row 16 could not run because its Command cell opens with prose (no cmd: span), and row 17 (`--consumers`) exits 2 COULD-NOT-CHECK on merged main while all five consumers claims hold by hand. `statusgen brief --check-verified` with a hypothetical flip exits 1. Advancing needs rows 16 and 17 re-authored, tracked with the other row re-authors at #1927. All three RISK-VALUE lines are DERIVED.
- Grounded expectation (written from the brief text before any diff or test was read): ReopenIssue on the seam and both backends plus an inventory row; both modes in modes(), the dispatcher and usage, and absent from rowModes(); self-withdraw chain = PR read, closed no-op, decision-label refusal, draft gate, login AND id pin, comment then close not_planned, no R-1 call; verify-gate-refire = verifier-only, verify-gate label, open no-op, mandatory --reason, reopen then comment then close with no reason, no R-1 call; reopenItem helper and a revised package doc line; manifest usage line naming the human-ruled BATCH lane; workflows untouched; no --force, --yes or env override. All of it holds on main (lanes.go, verbs.go:24-36, main.go:61-70, github.go:12-18 and 196-206, forge.go ReopenIssue).
- Witness rows 2 and 14 fail only because the check:ci unshare sandbox has loopback DOWN (httptest dial: network is unreachable). The same commands in the same container without unshare exit 0.
- Witness row 1 fails for the same loopback reason plus two known environment issues: bookworm git 2.39.5 (deskevidence merge-tree exit 129; deskgit and deskwt multi-valued origin or pushurl list reset) and desksourceguard TestDefaultPlatform (the container is linux-arm64, which is not a platform desk-tools publishes). None is brief-16 code. The darwin row 1 is exit 0 under Go 1.25.0.
- Row 16 is a check-definition failure: its Command cell is prose-led, so verifyrun reads the code span pr.Author.ID and records could-not-run. The mutation's substance passes by hand. The Command cell needs a cmd: code span so the witness can run it.
- Row 17 is a check-definition failure of the #1281 class: the brief (#996) and its implementation (#1172) never share a diff, so --consumers cannot corroborate from any single base. The substance holds by hand.
- statusgen brief --check-verified on a throwaway no-hardlinks clone, with the README row flipped to verified and a dated Verified cell: exit 1 against main's existing witness (every check:ci row could-not-run on darwin). With this run's Linux witness appended, still exit 1: 'verified outcome requires passing execution witnesses: row 1: fail; row 2: fail; row 14: fail; row 16: could-not-run; row 17: fail'.
- Lint NOTICE (advisory): rows 3-12 and 14 are gotest-run-vacuous (an unanchored -run with no --- PASS assertion). By hand, each named test produced its own top-level --- PASS line, so none of these passes was vacuous.
- Lint NOTICE (advisory, for the review gate): risk-files-crossread. The brief answers all four risk questions no, but declares tools/desk/internal/deskkit/forge.go, a security-path trigger. The gate derivation correctly gives model; whether the risk inputs should change is a human question.
- The row 9 Expect says the reason appears in 'both comment bodies', but Task 3 specifies ONE comment. The implementation posts one comment that states the reason for both the reopen and the re-close; the test checks at least two occurrences. This is loose wording in the brief, not a defect.
- Toolchains: host go1.27.1 darwin/arm64; CI pin go1.25.0 via GOTOOLCHAIN; statusgen built from the clone at b0088804294b (host build reports dev).


Blocking: the witness records rows 1, 2 and 14 as fail, for environment reasons only (loopback DOWN in the unshare sandbox, git 2.39.5, linux-arm64). Row 16 is could-not-run and row 17 exits 2; both are check-definition failures whose substance passes by hand. check-verified exits 1. No row showed a defect in the shipped lanes: rows 1-16 pass by hand on darwin, and row 17's claims hold by hand. Status stays at implemented.

VERIFY: BLOCKED

### Non-implementer verifier run: 2026-10-02T22:47:48Z (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main e1d99484ffd91b649ea45e10a1cecf4ba2a4924b

Runner is not the implementer. Own detached temporary worktree at the merged-main commit named above (equal to origin/main at run time). gate: model; risk answers regulatory no, customer no, irreversible no, sensitive-data no. Stream README row 16 reads `implemented`. Toolchain: host go1.27.1 darwin/arm64 (the module pins go 1.25.0), statusgen v1.0.31. Every go command ran under a throwaway HOME with the real build and module caches. Implementation: PR #1172 (squash commit 5f906464a); the brief was authored in PR #996 (d97abb672).

| # | Command | Expect | Observed (exit + key output line) | Date / runner |
|---|---------|--------|-----------------------------------|---------------|
| 1 | cd tools/desk && go build ./... && go test ./... | exit 0 | exit 0; 96 packages ok, 0 FAIL, on host go1.27.1. cmd/deskclose ok (44.2s), internal/regression ok (48.6s, inside its 60s deadline), internal/avatar ok. A first attempt that redirected the temp directory to a long scratch path and carried two stray shell variables gave exit 1 in four packages (cmd/commsgw, cmd/deskpreflight, cmd/writeguard, internal/deskkit); all four were caused by that harness (unix-socket path over the length limit, path-sensitive fixtures, a test command that expands a variable named S) and pass with the host default temp directory and a clean environment. The recorded result is the clean literal run | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 2 | cd tools/desk && go test ./cmd/deskclose/... -count=1 | exit 0; the four existing modes unmodified and green alongside the two new modes | exit 0; ok tools/desk/cmd/deskclose | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 3 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v | exit 0; one comment then one close, no other item touched | exit 0; --- PASS: TestSelfWithdrawSucceedsOnOwnDraft; 5 subtests PASS; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 4 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v | refused; zero forge writes | exit 0; --- PASS: TestSelfWithdrawRefusesNonAuthor; 1 subtest PASS; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 5 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v | refused; zero writes | exit 0; --- PASS: TestSelfWithdrawRefusesNonDraft; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 6 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v | refused by refuseDecisionItem before the authorship check | exit 0; --- PASS: TestSelfWithdrawRefusesDecisionLabelled; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 7 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v | login matches but id differs, or id unpinned: refused | exit 0; --- PASS: TestSelfWithdrawIDPinRejectsLoginOnlyMatch; 2 subtests PASS; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 8 | cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v | R-1 unsigned; still succeeds | exit 0; --- PASS: TestSelfWithdrawIgnoresUnsignedRuling; 0 FAIL. In lanes.go the names gateFor and authorize appear only in comments (lines 16, 18, 179, 377), never as a call | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 9 | cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v | exit 0; ReopenIssue then PostComment then CloseIssue on the same item | exit 0; --- PASS: TestVerifyGateRefireSucceedsAsVerifier; 2 subtests PASS; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 10 | cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v | refused or could-not-check per role; zero reopen or close | exit 0; --- PASS: TestVerifyGateRefireRefusesNonVerifier; 4 subtests PASS; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 11 | cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v | refused, naming the missing label; zero writes | exit 0; --- PASS: TestVerifyGateRefireRefusesUnlabelledItem; 4 subtests PASS; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 12 | cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v | R-1 unsigned; still succeeds | exit 0; --- PASS: TestVerifyGateRefireIgnoresUnsignedRuling; 0 FAIL | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 13 | grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml | at least 2; workflows untouched | exit 0; count 4 (lines 29, 97, 132, 298). git diff origin/main -- .github/workflows is 0 bytes, which says nothing on merged main where HEAD equals origin/main; the real check is that the implementing commit 5f906464a lists no .github path in its stat, and it lists none | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 14 | cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1 | exit 0 on every chained command | exit 0; --- PASS: TestReopenIssueOpBothBackends with github and gitlab subtests PASS; the three chained runs each print ok, none prints a no-tests notice; go test -list confirms all four names exist | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 15 | grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go | each total at least 1 | exit 0; self-withdraw total 2 (inventory 0, main.go 2); verify-gate-refire total 5 (inventory 3, main.go 2) | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 16 | Mutation as the row describes, applied to a scratch copy of the tree at the same commit (the home worktree was left untouched): lanes.go line 239 changed from 'if pr.Author.ID != self.id {' to 'if false && pr.Author.ID != self.id {', then go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1; restore and re-run | mutant exit 1 with TestSelfWithdrawIDPinRejectsLoginOnlyMatch failing; restored exit 0 | Mutant: exit 1; the only failing test is TestSelfWithdrawIDPinRejectsLoginOnlyMatch (subtest: login matches, id does not; 'want exit 5, got 0'); 18 other PASS lines. Restored: diff 0 bytes, exit 0. Substance passes by hand | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 17 | statusgen --root . --consumers --brief forge-neutral/16 | exit 0; every consumers claim corroborated | As authored on merged main: exit 2, 'COULD-NOT-CHECK: assay:assay:forge-neutral:16 is not in the diff against e1d99484…, so this run carries no evidence about its claims'. In a scratch clone against the implementing commit's diff (base = its parent): exit 2, same message. In the same scratch clone against the AUTHORING commit's diff (d97abb672, base = its parent): exit 0, '4 corroborated, 0 disproved, 1 unchecked' (the workflow entry is out-of-scope, a reviewer judgement). The row does not pass as authored on merged main | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |

Execution witness (`statusgen verifyrun --brief … --dry-run`, darwin host, exit 2; nothing written to the brief):
- Rows 1-12, 14 and 17 (check:ci): held, no result. The witness re-executes check:ci rows network-off through `unshare --net`, a Linux facility this host lacks.
- Row 13: pass, exit 0, sha256:7de1555df0c2.
- Row 15: pass, exit 0, sha256:edaa14e07dff.
- Row 16: held, no result. The Command cell opens with prose, so the witness reads the code span pr.Author.ID as the command and declines to execute it.
- Witness-proven: 2 of 17.

Findings:
- By hand, rows 1-16 pass (row 16 by a direct mutation on a scratch copy). Row 17 exits 2 as authored. Nothing observed points at a defect in the shipped lanes.
- The environment blocker is unchanged: #1800 is still open (this darwin host has no network-off sandbox for the check:ci witness). #1281 (the consumers row cannot corroborate a brief whose authoring and implementing changes never share a diff) is still open. #1925 and #1926 (the Linux witness sandbox leaves loopback down; the witness image ships an old git), which the 2026-09-30 Linux witness hit on rows 1, 2 and 14, are both still open. #1491 is open.
- Two rows also cannot pass under any host as written. Row 16 has no machine-runnable command. Row 17 can only be corroborated against the authoring change's diff, never on merged main. Both need re-authoring before a witness can turn green.
- New in this run for row 17: the consumers check DOES exit 0 against the authoring change's diff, because every entry there is a follow-up or fixed-here claim made by that change. Earlier runs tried only the implementing commit and its parent.
- What changed since the 2026-09-27 record (at b227b40768db): the Verify table and frontmatter of this brief are byte-identical; the brief gained Evidence only (#1783, #1950). Of that record's declared inputs, six files changed: this brief (Evidence only), the forge inventory (one unrelated op row added by #1851), brief 13 (its own Evidence), deskclose manifest.go and verbs.go (an outbound-write override hook, #1919), deskkit forge.go (#1685, #1851, #1917; no ReopenIssue line touched) and deskkit trust.go (#1727, #2040). lanes.go, main.go, github.go, authority.go, superseded.go, disposition.go, the deskclose forge.go, roletoken.go, the stream README and the verify-gate close workflow are unchanged. statusgen moved from v1.0.27 to v1.0.31.
- Row 1 differs from earlier runs: the literal command now exits 0 on host go1.27.1 (the earlier avatar golden, commsloop and loopengine failures did not recur). internal/regression finished in 48.6s, inside its fixed 60s deadline.
- Vacuity checks. Rows 3-12 and 14 use unanchored -run patterns; each named test printed its own top-level PASS line under -v, so none matched nothing. All eleven lane tests and the reopen test were added by the implementing commit (#1172). Row 15's two strings were introduced into main.go and the inventory by that same commit, so the grep would fail on a tree without the work. Row 13's strings predate the brief (sender.type from the 2026-09-04 workflow commit; the reopen call from that commit and #1181); that is by design, since the row asserts an existing guard is still present, but its count would be 4 with or without this brief's work.
- Row 14's Expect says TestForgeNoPassthrough is implicitly covered by the golden and coverage run. None of the four -run patterns matches that test name, so row 14 does not execute it. It exists and passes within row 1's whole-module run.
- Row 9's Expect speaks of both comment bodies; the lane posts one comment. Loose wording in the row, noted by the previous run as well.

Risk-bearing values (enumeration over the implementing diff: both new lanes, ReopenIssue on both backends, mode registration, manifest usage text; the diff touches the forge seam, a risk-classed path):
- pr.Author.ID != self.id @ tools/desk/cmd/deskclose/lanes.go:239 (authorship id pin)
- deskkit.SameActor(pr.Author.Login, self.login) @ tools/desk/cmd/deskclose/lanes.go:229 (authorship login pin)
- ident.ID == 0 @ tools/desk/cmd/deskclose/lanes.go:160 (an unpinned roster id is refused)
- roleVerifier = "verifier" @ tools/desk/cmd/deskclose/lanes.go:48, gated at lanes.go:345
- VerifyGateLabel = "verify-gate" @ tools/desk/internal/deskkit/trust.go:298, gated at lanes.go:412
- reasonNotPlanned = "not_planned" @ tools/desk/cmd/deskclose/verbs.go:41 (self-withdraw close, lanes.go:272); the refire close passes an empty reason (lanes.go:457)
- rowModes() = {duplicate, superseded, review-request} @ tools/desk/cmd/deskclose/verbs.go:36 (neither new mode can be a manifest row)
- No numeric threshold, bound, tolerance, ratio, timeout or limit is introduced.

Ranking: the id pin first (a wrong pin lets an App close a draft it did not author; a close is reversible by a reopen, but the lane's trust claim rests on it), then the login pin and the id-0 refusal, then the role and label gates (backed by the untouched server-side close guard), then the state reason and the rowModes literal (reversible by an edit).

RISK-VALUE: DERIVED — pr.Author.ID != self.id @ tools/desk/cmd/deskclose/lanes.go:239 — a numeric user id is the one field a same-named or re-registered account cannot reproduce, so authorship must match the roster-pinned id and not the login alone; the row 16 mutant shows the comparison is live, reddening exactly the id-pin test.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ tools/desk/cmd/deskclose/lanes.go:48 — it must equal the role the loop-to-role table binds a verify-desk session to ("verify-desk": "verifier" @ tools/desk/internal/deskkit/roletoken.go:45); the two literals match.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ tools/desk/internal/deskkit/trust.go:298 — it must be the string the server-side close guard keys on (the verify-gate close workflow, line 57: contains(github.event.issue.labels.*.name, 'verify-gate')); the two strings match.

Status stays at implemented.

VERIFY: BLOCKED — 16 of 17 rows pass by hand (rows 1-16); row 17 exits 2 as authored on merged main; the execution witness proves 2 of 17 on this host (#1800, open), and rows 16 and 17 need re-authoring (#1281, open) before any witness can pass

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-04 claude-opus-5-5-verifier

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main fe12ee0c9. Hand runs used the darwin-arm64 host (go1.27.1, with go1.25.0 for one cross-check), offline: GOPROXY=off, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null, no forge calls. statusgen was built from source at fe12ee0c9. Expectations were derived from the brief's Verify table before the earlier Evidence was read.

Why this re-run: since the last run (e1d99484f), two inputs changed: brief forge-neutral/13 and the deskkit forge.go file. Neither touches the widened deskclose lanes.
- brief-13 went from version 1 to 2. Only its rows 8 and 9 grep commands changed, re-authored for decidability (#1862).
- forge.go gained additive fields: PullRequest.CrossRepo, the RepoCommit Parents/Files fields and the RefComparison Commits fields. It also has doc changes for ListCommentsTyped and GetCommit. The GitHub backend now paginates ListCommentsTyped over change threads. The GitLab backend derives CrossRepo in GetPullRequest.
- The deskclose command directory has no diff since e1d99484f. ReopenIssue and CloseIssue are unchanged on both backends, and so are the inventory and the verify-gate-close workflow.
- The lanes code reads none of the changed surfaces. ListCommentsTyped is used only by the pre-existing modes (authority, superseded, triage), and row 2 covers those. GetPullRequest gains a field that the lane does not read.

#### Hand run (by hand, against fe12ee0c9)

| # | Command | Expect | Observed (exit + key output line) | Date / runner |
|---|---------|--------|-----------------------------------|---------------|
| 1 | build + full desk-tools test suite | exit 0 | go build: exit 0. Full test run: exit 1 at host load average ~35 on 16 CPUs (93 packages ok). Six packages failed, all outside this brief: commsloop, deskmerge, deskpr, deskwt, loopengine, regression. Re-run alone, each exits 0: commsloop ok 11.5s, deskmerge ok 121.3s, deskpr ok 162.2s, loopengine ok 19.7s. deskwt and regression timed out alone at load ~34; at load ~7-10 they pass, deskwt ok 122.7s and regression ok 32.4s (go1.27.1), and also under the CI pin go1.25.0 (116.6s and 35.8s). PASS by hand, with the load timeouts disclosed. | 2026-10-04 assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config), darwin host |
| 2 | deskclose package, count=1 | exit 0, existing modes green alongside the new ones | exit 0; ok deskclose 59.5s | same |
| 3 | TestSelfWithdrawSucceedsOnOwnDraft | exit 0 | exit 0; PASS with 5 subtests (abandoned; superseded --by; superseded --by typed change; already-closed no-op; dry-run) | same |
| 4 | TestSelfWithdrawRefusesNonAuthor | exit 0, refused | exit 0; PASS | same |
| 5 | TestSelfWithdrawRefusesNonDraft | exit 0, refused | exit 0; PASS | same |
| 6 | TestSelfWithdrawRefusesDecisionLabelled | exit 0, refused | exit 0; PASS | same |
| 7 | TestSelfWithdrawIDPinRejectsLoginOnlyMatch | exit 0, login-only match refused | exit 0; PASS with 2 subtests (login matches but id does not; roster pins no id) | same |
| 8 | TestSelfWithdrawIgnoresUnsignedRuling | exit 0 | exit 0; PASS | same |
| 9 | TestVerifyGateRefireSucceedsAsVerifier | exit 0 | exit 0; PASS with 2 subtests | same |
| 10 | TestVerifyGateRefireRefusesNonVerifier | exit 0, refused | exit 0; PASS (5 PASS lines) | same |
| 11 | TestVerifyGateRefireRefusesUnlabelledItem | exit 0, refused | exit 0; PASS (5 PASS lines) | same |
| 12 | TestVerifyGateRefireIgnoresUnsignedRuling | exit 0 | exit 0; PASS | same |
| 13 | grep count of sender.type plus gh issue reopen in the verify-gate-close workflow | at least 2 | exit 0; count 4. The workflow is unchanged since e1d99484f, and implementing commit 5f906464a touched no workflow path. | same |
| 14 | ReopenIssue op on both backends, plus the GitHub golden, GitLab golden and GitLab coverage tests | exit 0 | exit 0. TestReopenIssueOpBothBackends github and gitlab subtests PASS. The reopen_issue golden case PASSes on both backends. 4 ok lines, 0 "no tests to run". (I added -v to all four chained commands so the subtests show; this is the only deviation.) | same |
| 15 | grep counts of self-withdraw and verify-gate-refire in the deskclose main and the forge-gitlab inventory | each total at least 1 | exit 0; self-withdraw total 2 (main 2, inventory 0); verify-gate-refire total 5 (main 2, inventory 3) | same |
| 16 | mutation: disable the id comparison in the self-withdraw pin (lanes line 239) | mutant: TestSelfWithdrawIDPinRejectsLoginOnlyMatch fails; restored: exit 0 | Done in a separate scratch clone at fe12ee0c9, with line 239 set to "if false && pr.Author.ID != self.id". Mutant: exit 1. Only TestSelfWithdrawIDPinRejectsLoginOnlyMatch fails, in subtest "login matches, id does not", with "want exit 5, got 0"; 18 other PASS lines. Restored: 0-byte diff, exit 0. PASS | same |
| 17 | statusgen consumers check for forge-neutral/16 | exit 0 | As authored on merged main: exit 2, "COULD-NOT-CHECK: assay:assay:forge-neutral:16 is not in the diff against fe12ee0c9". Re-scoped to the authoring commit d97abb672 with its parent as base (scratch clone): exit 0, "4 corroborated, 0 disproved, 1 unchecked" (the workflow entry is out of scope). FAIL as authored (#1281 class); the substance holds. | same |

Rows passing by hand: 16 of 17 (rows 1-16). Row 17 fails as authored.

#### Execution witness (Linux, network-off)

The witness was produced by "statusgen verifyrun" in a throwaway container. Its setup:
- Image: golang:1.25-trixie, already cached locally and never pulled; digest sha256:2c4c60ef415fbfa5e90300722293bef36c5e63fae17570ce18f580af933dbd73.
- Inside the container: go1.25.14 linux/arm64, git 2.47.3, unshare present.
- Isolation: run with --network none, GOPROXY=off, GOFLAGS=-mod=readonly and the host module cache mounted read-only.
- Checkout: a scratch clone pinned to fe12ee0c9, with its origin/main also pinned to fe12ee0c9.
- Disclosure: the container ran with --security-opt seccomp=unconfined, which the desk allowed for this throwaway, network-off container only, so that unshare can create the network namespace. It ran as root.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | fail exit=1 | sha256:b7461bd9fb76 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 | sha256:a5c46a21fda1 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 | sha256:ab5c4f0c002e | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 | sha256:6806c50c3e5e | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 | sha256:c02fcf872558 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 | sha256:685d3f13bc28 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 | sha256:7a2cce322453 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 | sha256:43df403486e1 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 | sha256:8a8ca605f77b | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 | sha256:2255758837f9 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 | sha256:b00870f6638b | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 | sha256:c6a3b2950922 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:7de1555df0c2 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 | sha256:04b13600c301 | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 16 | `pr.Author.ID` | could-not-run exit=- — prose-led-command: not executed; the first span pr.Author.ID is a code identifier, not a command. Mark the command with a cmd: code span | sha256: | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |
| 17 | `statusgen --root . --consumers --brief forge-neutral/16` | fail exit=2 | sha256:bb4da900044c | 2026-10-04 | assay-verifier-app[bot] @ fe12ee0c90b9 (on-behalf-of human:ian) (git-config) |

verifyrun exit 2. "statusgen verifyrun --check" summary, exit 2: **14 pass, 2 fail, 1 could-not-run/missing (of 17 Verify rows)**.

A darwin-host witness was also taken. It gave exit 2, "2 pass, 0 fail, 15 could-not-run/missing (of 17 Verify rows)": the check:ci rows could not run because this host has no network-off sandbox (#1800). It was discarded in favour of the Linux table above.

#### Findings

- **Witness rows 2 and 14 now pass.** The 2026-09-30 Linux witness failed them. statusgen at fe12ee0c9 brings loopback up inside the namespace (#1925 fixed in source). The trixie image's git 2.47.3 avoids the old-git failure (#1926).
- **Witness row 1 fails for container-only reasons.** No failure is in brief-16 code, and deskclose and deskkit are green. Targeted re-runs in the same image showed:
  - desktoken (2 tests) and scanloop (1 test) fail only because the container ran as root, which defeats their unwritable or unreadable fixtures. Both pass as uid 1000.
  - desksourceguard TestDefaultPlatform fails because linux-arm64 is not a platform desk-tools publishes. This is the same as the prior run.
  - deskdispatch: 8 stamp-identity and review-fresh tests exit 6, because the model-stamp step cannot resolve which forge serves medici-finance/assay.
  - regression TestReg786FleetHardening fails because the create-fleet-gitlab fixture's T1 and T2 checks fail in the container.
  - deskdispatch and regression both pass on the darwin host, so their container failures look environmental (the scratch clone's origin is a local path, and the network is off). I did not root-cause them further. The desk may want to file the deskdispatch and create-fleet-gitlab container failures as a test-hermeticity issue; under this brief's hard limits I did not file anything.
- **Row 16** is a check-definition gap: its Command cell opens with prose, so verifyrun cannot run it. The mutation itself proves the id pin live.
- **Row 17** is the #1281 class: the brief (#996) and its implementation (#1172) never share one diff, so the consumers check cannot corroborate on merged main. Re-scoped to the authoring commit, all in-scope claims corroborate.
- No row showed a defect in the shipped lanes.

#### Risk-bearing values (enumerate, rank, derive)

All three were enumerated with file:line in the deskclose lanes, deskkit trust and roletoken sources, and the verify-gate-close workflow. They are ranked by blast radius: the authorship pin first, because a wrong value lets any App close another App's draft.
1. Authorship id pin: lanes.go:239 compares pr.Author.ID with the roster-pinned id. The login pin is at lanes.go:229, and id 0 is refused at lanes.go:160. Row 16's mutation proves it live.
2. Verifier role literal: "verifier" at lanes.go:48. It matches the verify-desk to verifier mapping at roletoken.go:45 and is gated at lanes.go:345.
3. verify-gate label: VerifyGateLabel = "verify-gate" at trust.go:298, checked at lanes.go:412. It matches the workflow's label condition at verify-gate-close.yml:57.

RISK-VALUE DERIVED: pr.Author.ID != self.id @ lanes.go:239 — rows 7 and 16 show the login-only match is refused, and that the mutant lets it through.
RISK-VALUE DERIVED: roleVerifier = "verifier" @ lanes.go:48 — equals the roletoken verify-desk mapping at roletoken.go:45; row 10 refuses non-verifier roles.
RISK-VALUE DERIVED: VerifyGateLabel = "verify-gate" @ trust.go:298 — equals the label the verify-gate-close workflow keys on (line 57); row 11 refuses unlabelled items.

VERIFY: BLOCKED — 16 of 17 rows pass by hand (rows 1-16). Row 17 exits 2 as authored on merged main (#1281, open). The Linux network-off witness proves 14 of 17. Witness row 1 fails only on container environment limits outside this brief. Row 16 (prose-led command) and row 17 (consumers) need re-authoring, tracked at #1927, before the witness can pass. #1800 remains open for the darwin host.
### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-07 claude-opus-5-5-verifier

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main dde4fbeaead9c173e8355869e06d86e8e9eee446 (origin/main at run time), in a detached temporary worktree. The runner is not the implementer. Hand runs used the darwin-arm64 host (go1.27.1), offline: GOPROXY=off, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null, no forge calls. statusgen v1.0.32 was called as the installed binary directly, with no credential variables in its environment. Expectations were written down from the brief's Task and Verify sections before any diff, test body or earlier verdict was read.

Why this re-run: since the 2026-10-04 run (fe12ee0c9), deskkit forge.go, forge_github.go and forge_gitlab.go changed, the forge-gitlab inventory changed, and deskclose authority.go changed (a whitespace-only edit to one comment). The brief's Verify table did not change: row 16's Command cell still opens with prose, and row 17 is still the merged-main consumers check. Inventory note: ReopenIssue is now inventory row 46 (row 38 is GetIssueTyped); the row credits forge-neutral brief 16. This is numbering drift in the brief text, not a behaviour gap.

#### Hand run (against dde4fbeaead9)

| # | Command | Expect | Observed (exit + key output line) | Date | Runner |
|---|---------|--------|-----------------------------------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | exit 0 | exit 0; 103 packages ok, 0 FAIL, 0 cached; deskclose ok 12.6s, internal/deskkit ok 279.9s. Host load average about 20-29 on 16 CPUs; no package timed out on this run | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | exit 0; existing modes green alongside the two new ones | exit 0; ok tools/desk/cmd/deskclose 2.96s | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | exit 0 | exit 0; PASS with 5 subtests (abandoned; superseded --by; superseded --by typed change; already-closed no-op; dry-run writes nothing) | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | refused, zero writes | exit 0; PASS, with the subtest "id matches, login does not" | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | refused, zero writes | exit 0; PASS | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | refused by refuseDecisionItem | exit 0; PASS | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | login-only match refused | exit 0; PASS with 2 subtests (login matches but id does not; roster pins no id for the role) | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | succeeds with R-1 unsigned | exit 0; PASS | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | reopen, comment, close in order | exit 0; PASS with 2 subtests (already open is an idempotent no-op; dry-run writes nothing) | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | refused per role, zero writes | exit 0; PASS with 4 subtests (worker; reviewer; desk; unresolved) | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | refused naming the label, zero writes | exit 0; PASS (5 PASS lines) | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | succeeds with R-1 unsigned | exit 0; PASS | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | at least 2 | exit 0; count 4. The workflow has no diff since fe12ee0c9, and implementing commit 5f906464a touched no workflow path | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | exit 0 on every chained command | exit 0; TestReopenIssueOpBothBackends github and gitlab subtests PASS; 4 ok lines, none reporting no tests | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | each total at least 1 | exit 0; self-withdraw total 2 (main 2, inventory 0); verify-gate-refire total 5 (main 2, inventory 3) | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 16 | Mutation in the home worktree: lanes.go line 239 changed to "if false && pr.Author.ID != self.id {", then `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1 -v`; restored with git checkout and re-run | mutant exit 1; restored exit 0 | Mutant: exit 1. Only TestSelfWithdrawIDPinRejectsLoginOnlyMatch fails, in subtest "login matches, id does not", with "want exit 5, got 0"; 18 other PASS lines. Restored: 0-byte diff, exit 0. PASS | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 17 | `statusgen --root . --consumers --brief forge-neutral/16` | exit 0 | As authored on merged main: exit 2, "COULD-NOT-CHECK: assay:assay:forge-neutral:16 is not in the diff against dde4fbeaead9…". Re-scoped to authoring commit d97abb672 with base d97abb672^: exit 0, "4 corroborated, 0 disproved, 1 unchecked" (the workflow entry is out of scope). FAIL as authored (#1281 class); the substance holds | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |

Rows passing by hand: 16 of 17 (rows 1-16). Row 17 fails as authored.

#### Execution witness (darwin host)

statusgen v1.0.32 verifyrun ran on the host, without a dry run, and exited 2. The --check summary: "2 pass, 0 fail, 15 could-not-run/missing (of 17 Verify rows)". Rows 13 and 15 pass. Rows 1-12, 14 and 17 are check:ci rows, which need a network-off sandbox; this darwin host has none (#1800). Row 16 could not run as a prose-led command. The witness lines are saved separately (witness-table.md). The pinned harness image in the paired-versions harness block is not cached on this host. No Linux container witness was taken: the 2026-10-04 run's seccomp-unconfined allowance applied to that run only.

#### Findings

- **Blocker still reproduces.** Row 16's Command cell still opens with the code identifier pr.Author.ID, so verifyrun reports "prose-led-command: not executed". Row 17 still exits 2 on merged main, because the brief (#996) and its implementation (#1172) never share one diff. Both are tracked at #1927, and the brief's Verify table is unchanged since that issue was opened.
- **Row 1 is clean this run.** It exits 0 with 103 packages ok. The 2026-10-04 load timeouts did not recur.
- **No defect in the shipped lanes.** The forge seam changes since fe12ee0c9 leave ReopenIssue green on both backends, with the golden and coverage tests passing.
- **Doc drift.** The brief text says inventory "row 38", but the op is row 46 on main. This is cosmetic. Whoever re-authors under #1927 can fix it at the same time.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated over the deskclose lanes and verbs, the deskkit trust, roletoken and forgeidentity sources, and the verify-gate-close workflow. Ranked by blast radius:
1. Authorship id refusal of an unpinned roster id: ident.ID == 0 @ lanes.go:160, with the comparison pr.Author.ID != self.id @ lanes.go:239. A wrong value lets an App close a draft it did not author.
2. roleVerifier = "verifier" @ lanes.go:48.
3. VerifyGateLabel = "verify-gate" @ trust.go:298.
4. reasonNotPlanned = "not_planned" @ verbs.go:41. This is the close disposition, it is reversible, and it ranks last.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:51 "0 when unpinned"), so refusing 0 means a login-only match never passes; rows 7 and 16 show the id half is a live control.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk to verifier loop binding at roletoken.go:45, the role a verify-desk session mints; row 10 refuses every other role.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:298 — equals the label the server-side guard keys on (verify-gate-close.yml:57), so the lane's scope and the independent guard's scope match exactly; row 11 refuses unlabelled items.

VERIFY: BLOCKED — 16 of 17 rows pass by hand (rows 1-16); row 17 exits 2 as authored on merged main (#1281 class). The darwin witness is 2 of 17, with check:ci rows needing a sandbox (#1800). Rows 16 and 17 need re-authoring under #1927 before any witness can pass.

Attached to #1927: https://github.com/medici-finance/assay/issues/1927#issuecomment-6038228849

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-16 claude-opus-5-5-verifier

Verification-Attestation: medici-finance/assay#3138 run=ade5a525ef01eb003a42dbaa90d660cb8812aaf05b09d13f4aa517f01fbc2444 source=1948dc0873705930b202f0e747047df844010d1a brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=any

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main 1948dc0873705930b202f0e747047df844010d1a, in a detached temporary worktree. The runner is not the implementer. Delivering change: 5f906464a (#1172). Hand runs used the darwin-arm64 host (go1.27.2, git 2.56.0, statusgen v1.0.45), offline: GOPROXY=off, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null, no credential variables, no forge calls by any row. Expected outcomes were written down from the brief's Task and Verify sections before any test body or earlier verdict was read.

Why this re-run: since the 2026-10-07 run (dde4fbeaead9), the deskclose package changed, including the lanes source (#2457, write-boundary self-proof seams), and so did the deskkit forge seam on both backends. The workflow's only change was its Go version pin (one line, #2944), and its guard lines did not change. The brief's Verify table is unchanged: row 16 still opens with prose, and row 17 is still the merged-main consumers check.

| # | Command | Expect | Observed (exit + key output line) | Date / runner |
|---|---------|--------|-----------------------------------|---------------|
| 1 | Verify row 1 (build plus the full desk-tools suite) | exit 0 | exit 0; 112 packages ok, 0 FAIL; deskclose ok 7.7s, internal/deskkit ok 308.6s. Host load average about 17-28 on 16 CPUs | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 2 | Verify row 2 (deskclose package, count=1) | exit 0; existing modes green alongside the two new ones | exit 0; ok tools/desk/cmd/deskclose 2.88s | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 3 | Verify row 3 (TestSelfWithdrawSucceedsOnOwnDraft) | exit 0; exactly one comment then one close, on that item only | exit 0; PASS with 5 subtests (abandoned; superseded --by; superseded --by typed change; already closed is an idempotent no-op; dry-run writes nothing). The test asserts the writes are exactly [comment, close] on the draft, that no other item is touched, and that the disposition record is never read | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 4 | Verify row 4 (TestSelfWithdrawRefusesNonAuthor) | refused, zero writes | exit 0; PASS, with the subtest "id matches, login does not" | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 5 | Verify row 5 (TestSelfWithdrawRefusesNonDraft) | refused, zero writes | exit 0; PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 6 | Verify row 6 (TestSelfWithdrawRefusesDecisionLabelled) | refused by refuseDecisionItem before the authorship check | exit 0; PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 7 | Verify row 7 (TestSelfWithdrawIDPinRejectsLoginOnlyMatch) | login-only match refused, and an unpinned id refused | exit 0; PASS with 2 subtests (login matches, id does not; roster pins no id for the role) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 8 | Verify row 8 (TestSelfWithdrawIgnoresUnsignedRuling) | succeeds with R-1 unsigned | exit 0; PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 9 | Verify row 9 (TestVerifyGateRefireSucceedsAsVerifier) | reopen, then comment, then close, on the same item, with the reason stated | exit 0; PASS with 2 subtests (already open is an idempotent no-op; dry-run writes nothing). The test asserts exactly [reopen, comment, close] in that order on the card, no state reason on the re-close, and the reason appearing at least twice in the comment | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 10 | Verify row 10 (TestVerifyGateRefireRefusesNonVerifier) | refused or could-not-check per role, zero writes | exit 0; PASS with 4 subtests (worker; reviewer; desk (neither); unresolved) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 11 | Verify row 11 (TestVerifyGateRefireRefusesUnlabelledItem) | refused naming the label, zero writes | exit 0; PASS with 4 subtests (a closed pull request is not a card; a stated change kind is refused pre-flight; a decision-labelled card is refused; --reason is mandatory) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 12 | Verify row 12 (TestVerifyGateRefireIgnoresUnsignedRuling) | succeeds with R-1 unsigned | exit 0; PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 13 | Verify row 13 (grep count of sender.type plus gh issue reopen in the verify-gate-close workflow) | at least 2 | exit 0; count 4. The only change to the workflow since the implementation is the GO_VERSION pin (1.25.0 to 1.27.2); the sender.type read (line 98) and both reopen calls (lines 133 and 299) are intact | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 14 | Verify row 14 (ReopenIssue on both backends, plus the GitHub golden, GitLab golden and GitLab coverage tests) | exit 0 on every chained command | exit 0; TestReopenIssueOpBothBackends github and gitlab subtests PASS; 4 ok lines, none reporting no tests | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 15 | Verify row 15 (grep counts of both mode names in the deskclose main and the forge-gitlab inventory) | each total at least 1 | exit 0; self-withdraw total 2 (main 2, inventory 0); verify-gate-refire total 5 (main 2, inventory 3) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 16 | Verify row 16 (mutation of the id half of the authorship pin). Done in a throwaway clone at 1948dc087, outside the admitted worktree: lanes line 239 changed to "if false && pr.Author.ID != self.id {", then the TestSelfWithdraw tests run with -v; restored with git checkout and run again | mutant exit 1; restored exit 0 | Mutant: exit 1. Only TestSelfWithdrawIDPinRejectsLoginOnlyMatch fails, in subtest "login matches, id does not", with "want exit 5, got 0"; 18 other PASS lines. Restored: 0-byte diff, exit 0. PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 17 | Verify row 17 (statusgen consumers check for forge-neutral/16) | exit 0 | As authored on merged main: exit 2, "COULD-NOT-CHECK: assay:assay:forge-neutral:16 is not in the diff against 1948dc087…". Re-scoped in a throwaway clone to authoring commit d97abb672 (#996) with base d97abb672^: exit 0, "4 corroborated, 0 disproved, 1 unchecked" (the unchecked entry is the out-of-scope workflow). The row fails as authored (#1281 class); the substance holds | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |

Rows passing by hand: 16 of 17 (rows 1-16). Row 17 is could-not-check as authored.

Execution witness: statusgen v1.0.45 verifyrun was run with --dry-run on this darwin host and exited 2. Its table was not written back, so this block keeps only the hand runs. Rows 13 and 15 pass in it. Rows 1-12, 14 and 17 are check:ci rows, and they could not run because this host has no unshare network sandbox. Row 16 could not run because its Command cell is prose-led (the first code span is pr.Author.ID).

#### Findings

- **No defect in the shipped lanes.** The deskclose changes since dde4fbeaead9 (#2457 among them) leave every lane test green. The id half of the pin is still a live control (row 16). ReopenIssue is still pinned on both backends' wire.
- **The blocker is still the check definition.** Row 16 opens with prose, so verifyrun cannot execute it. Row 17 cannot corroborate on merged main, because the authoring PR (#996) and the implementation (#1172) never share one diff. Both rows need re-authoring before any witness can pass. #1281 is open. #1927's body no longer lists this brief, although the 2026-10-07 run attached its result there.
- **Doc drift (cosmetic, carried over).** The brief text says inventory "row 38". The ReopenIssue op sits on a later row on main.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated over the lanes and verbs sources in the deskclose package, the deskkit trust, roletoken and forgeidentity sources, and the verify-gate-close workflow, at 1948dc087:
- ident.ID == 0 refusal @ lanes.go:160
- pr.Author.ID != self.id @ lanes.go:239
- roleVerifier = "verifier" @ lanes.go:48
- VerifyGateLabel = "verify-gate" @ trust.go:298
- the "verify-desk": "verifier" binding @ roletoken.go:45
- the workflow label condition 'verify-gate' @ verify-gate-close.yml:58
- modeSelfWithdraw = "self-withdraw" and modeVerifyGateRefire = "verify-gate-refire" @ lanes.go:41-42
- becauseSuperseded = "superseded" and becauseAbandoned = "abandoned" @ lanes.go:52-53
- reasonNotPlanned = "not_planned" @ verbs.go:41

Ranked by blast radius:
1. The authorship id pin (lanes.go:160 and 239). If it is wrong, an App can close a draft it did not open.
2. The verifier role literal.
3. The verify-gate label.
4. The mode names, the --because values and the close reason. These are reversible names and dispositions, and need no derivation.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:51, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Row 7 covers both the mismatch and the unpinned case, and row 16 shows the comparison is load-bearing.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45, which is the role a verify-desk session mints. Row 10 refuses every other role, and an unresolved one.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:298 — equals the label the independent server-side guard keys on (verify-gate-close.yml:58). The lane's scope and the guard's scope are therefore the same set of issues. Row 11 refuses unlabelled items.

VERIFY: BLOCKED — 16 of 17 rows pass by hand (rows 1-16). Row 17 is could-not-check as authored on merged main (#1281 class). Row 16 is prose-led, so the witness cannot execute it. Both are check-definition gaps and need re-authoring. No implementation defect was found.

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-16 (second run) claude-opus-5-5-verifier

Verification-Attestation: medici-finance/assay#3193 run=8307081374b74f92a4fff1f9866c6e332c7a86ad9e7a5ff59a4d5685384a7793 source=74c4a5082a5fda52478770a57fc98786c1b57245 brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=any

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main 74c4a5082a5fda52478770a57fc98786c1b57245, in a detached temporary worktree. The runner is not the implementer. Delivering change: 5f906464a (#1172), a single-parent commit on 2024206eb that touched no workflow path. Hand runs used the darwin-arm64 host (go1.27.2, git 2.56.0, statusgen v1.0.45), offline: KUBECONFIG=/dev/null, a throwaway HOME and TMPDIR, no credential variables, no forge calls by any row. Expected outcomes were written down from the brief's Task and Verify sections before any test body or earlier verdict was read.

Why this re-run: since the earlier 2026-10-16 run (source 1948dc087), the deskkit forge seam changed on both backends (a new file-kind field on file reads, unrelated to ReopenIssue). The deskclose package, the verify-gate-close workflow and the forge-gitlab inventory did not change. The brief's Verify table is unchanged.

| # | Command | Expect | Observed (exit + key output line) | Date / runner |
|---|---------|--------|-----------------------------------|---------------|
| 1 | Verify row 1 (build plus the full desk-tools suite) | exit 0 | exit 0; 113 packages ok (3 served from the build cache: internal/cli, internal/deskfilestub, internal/gitversion), 0 FAIL; deskclose ok 1.3s, internal/deskkit ok 282.9s | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 2 | Verify row 2 (deskclose package, count=1) | exit 0; existing modes green alongside the two new ones | exit 0; ok tools/desk/cmd/deskclose 0.56s | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 3 | Verify row 3 (TestSelfWithdrawSucceedsOnOwnDraft) | exit 0; exactly one comment then one close, on that item only | exit 0; PASS with 5 subtests (abandoned; superseded --by; superseded --by typed change; already closed is an idempotent no-op; dry-run writes nothing) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 4 | Verify row 4 (TestSelfWithdrawRefusesNonAuthor) | refused, zero writes | exit 0; PASS, with the subtest "id matches, login does not" | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 5 | Verify row 5 (TestSelfWithdrawRefusesNonDraft) | refused, zero writes | exit 0; PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 6 | Verify row 6 (TestSelfWithdrawRefusesDecisionLabelled) | refused by refuseDecisionItem before the authorship check | exit 0; PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 7 | Verify row 7 (TestSelfWithdrawIDPinRejectsLoginOnlyMatch) | login-only match refused, and an unpinned id refused | exit 0; PASS with 2 subtests (login matches, id does not; roster pins no id for the role) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 8 | Verify row 8 (TestSelfWithdrawIgnoresUnsignedRuling) | succeeds with R-1 unsigned | exit 0; PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 9 | Verify row 9 (TestVerifyGateRefireSucceedsAsVerifier) | reopen, then comment, then close, on the same item, with the reason stated | exit 0; PASS with 2 subtests (already open is an idempotent no-op; dry-run writes nothing) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 10 | Verify row 10 (TestVerifyGateRefireRefusesNonVerifier) | refused or could-not-check per role, zero writes | exit 0; PASS with 4 subtests (worker; reviewer; desk (neither); unresolved) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 11 | Verify row 11 (TestVerifyGateRefireRefusesUnlabelledItem) | refused naming the label, zero writes | exit 0; PASS with 4 subtests (a closed pull request is not a card; a stated change kind is refused pre-flight; a decision-labelled card is refused; --reason is mandatory) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 12 | Verify row 12 (TestVerifyGateRefireIgnoresUnsignedRuling) | succeeds with R-1 unsigned | exit 0; PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 13 | Verify row 13 (grep count of sender.type plus gh issue reopen in the verify-gate-close workflow) | at least 2 | exit 0; count 4. The sender.type read (line 98) and both reopen calls (lines 133 and 299) are intact, and the workflow has no diff since source 1948dc087 | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 14 | Verify row 14 (ReopenIssue on both backends, plus the GitHub golden, GitLab golden and GitLab coverage tests) | exit 0 on every chained command | exit 0; TestReopenIssueOpBothBackends github and gitlab subtests PASS; 4 ok lines, none reporting no tests. A separate -v run shows "golden-pinned operation reopen_issue OK" on both backends | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 15 | Verify row 15 (grep counts of both mode names in the deskclose main and the forge-gitlab inventory) | each total at least 1 | exit 0; self-withdraw total 2 (main 2, inventory 0); verify-gate-refire total 5 (main 2, inventory 3) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 16 | Verify row 16 (mutation of the id half of the authorship pin). Done in a throwaway copy of the tree at 74c4a5082, outside the admitted worktree: lanes line 239 changed to "if false && pr.Author.ID != self.id {", then the TestSelfWithdraw tests run; restored and run again | mutant exit 1; restored exit 0 | Unmutated copy: exit 0. Mutant: exit 1; only TestSelfWithdrawIDPinRejectsLoginOnlyMatch fails, in subtest "login matches, id does not", with "want exit 5, got 0". Restored: byte-identical to the source file, exit 0. PASS | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 17 | Verify row 17 (statusgen consumers check for forge-neutral/16) | exit 0 | As authored on merged main: exit 2, "COULD-NOT-CHECK: assay:assay:forge-neutral:16 is not in the diff against 74c4a5082…". Re-scoped in a throwaway clone to authoring commit d97abb672 (#996) with base d97abb672^: exit 0, "4 corroborated, 0 disproved, 1 unchecked" (the unchecked entry is the out-of-scope workflow). The row is could-not-check as authored (#1281 class); the substance holds | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |

Rows passing by hand: 16 of 17 (rows 1-16). Row 17 is could-not-check as authored.

#### Findings

- **No defect in the shipped lanes.** Every lane test is green at 74c4a5082. The id half of the pin is still a live control (row 16). ReopenIssue is still pinned on both backends' wire.
- **The blocker is still the check definition.** Row 17 cannot corroborate on merged main, because the authoring PR (#996) and the implementation (#1172) never share one diff; #1281 is open. Row 16 opens with prose, so a verifyrun witness cannot execute it. Both rows need re-authoring before this item can pass as written.
- **Doc drift (cosmetic, carried over).** The brief text says inventory "row 38". The ReopenIssue op is row 46 on main.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated over the lanes and verbs sources in the deskclose package, the deskkit trust, roletoken and forgeidentity sources, and the verify-gate-close workflow, at 74c4a5082:
- ident.ID == 0 refusal @ lanes.go:160
- pr.Author.ID != self.id @ lanes.go:239
- roleVerifier = "verifier" @ lanes.go:48
- VerifyGateLabel = "verify-gate" @ trust.go:298
- the "verify-desk": "verifier" binding @ roletoken.go:45
- the workflow label condition 'verify-gate' @ verify-gate-close.yml:58
- modeSelfWithdraw = "self-withdraw" and modeVerifyGateRefire = "verify-gate-refire" @ lanes.go:41-42
- becauseSuperseded = "superseded" and becauseAbandoned = "abandoned" @ lanes.go:52-53
- reasonNotPlanned = "not_planned" @ verbs.go:41

Ranked by blast radius:
1. The authorship id pin (lanes.go:160 and 239). If it is wrong, an App can close a draft it did not open.
2. The verifier role literal.
3. The verify-gate label.
4. The mode names, the --because values and the close reason. These are reversible names and dispositions, and need no derivation.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:51, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Row 7 covers both the mismatch and the unpinned case, and row 16 shows the comparison is load-bearing.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45, which is the role a verify-desk session mints. Row 10 refuses every other role, and an unresolved one.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:298 — equals the label the independent server-side guard keys on (verify-gate-close.yml:58). The lane's scope and the guard's scope are therefore the same set of issues. Row 11 refuses unlabelled items.

VERIFY: BLOCKED — 16 of 17 rows pass by hand (rows 1-16). Row 17 is could-not-check as authored on merged main (#1281 class). Row 16 is prose-led, so a witness cannot execute it. Both are check-definition gaps and need re-authoring. No implementation defect was found.

### Non-implementer verifier re-run (Linux container witness) — 2026-10-24 claude-opus-5-5-verifier

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main 385cb29e5682dcb9a886b298076f722b4823ec1b in the dispatched detached home. The runner is not the implementer. This is the first run of the Verify table as re-authored on 2026-10-18 (c0416e119, #3164). The container-witnessable rows (1-12, 14) ran in the pinned verify-runner v1.0.59 image (`--network none`, read-only, principal-only roster) inside a host-opened and host-closed admission bracket. Rows 13, 15, 16 and 17 ran on the darwin-arm64 host (go1.27.2, git 2.56.0, statusgen v1.0.59) with KUBECONFIG=/dev/null and a throwaway HOME. The two `--rows` selections are disjoint and cover the whole table.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | fail exit=1 sandbox=container-netns | sha256:2fbb5a129215 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:e65fc29945f2 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:e3911552b7fe | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:6048b41e3d64 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:aa5c2d28fd8f | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:cb07fb5cfc54 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:b53e15910e88 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:f8379a8a9263 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:4e31f0645a5e | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:129dd16adbcb | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:66ffc17c2ad3 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:aa41f7315815 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:8721568cba1d | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:98685d6717c495aecd71bc3b8cb782aa9cc7dc0ac1332b029f60eb2c3a1c1104
Container-Image: sha256:c2e32c7ff99f67951174e8ff835d928d8999b1bb2ecdc7c63d3775528178640e
Verification-Attestation: medici-finance/assay#4296 run=69ae5029e2e6841c2198799ac9bf5f1d8c0d5805a8b8865a4851d7933b032bd0 source=385cb29e5682dcb9a886b298076f722b4823ec1b brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=69ae5029e2e6841c2198799ac9bf5f1d8c0d5805a8b8865a4851d7933b032bd0 source=385cb29e5682dcb9a886b298076f722b4823ec1b tree=sha256:98685d6717c495aecd71bc3b8cb782aa9cc7dc0ac1332b029f60eb2c3a1c1104 witness=sha256:2158d1b0eb8f56fa7c4726fd092c0727a6ce62a1c13e05026dbef4cf4af3288a opened=2026-10-24T17:10:16Z closed=2026-10-24T17:44:13Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:7de1555df0c2 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682+dirty (on-behalf-of human:ian) (forge-identity) |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682+dirty (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` | pass exit=0 | sha256:a3a44dabee91 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682+dirty (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682+dirty (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4296 run=69ae5029e2e6841c2198799ac9bf5f1d8c0d5805a8b8865a4851d7933b032bd0 source=385cb29e5682dcb9a886b298076f722b4823ec1b brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

Row results, observed against each row's Expect:

- Rows 2-12 and 14 pass in the bracketed container witness (verdict=match). Rows 13, 15 and 16 pass on the host. Row 13 counts 4 matching lines in verify-gate-close.yml. Row 15 counts self-withdraw 0 + 2 and verify-gate-refire 3 + 2 (inventory.md + main.go), so both totals are at least 1.
- Row 1 fails in the container witness. This is an environment limit, not a deskclose defect. The deskclose package is ok in that lane. The failures are in unrelated cmd packages and in internal/deskkit. Under amd64 emulation, several packages hit the 10m per-package timeout (#4323). Trust-dependent tests refuse against the container's principal-only roster (for example, statusgen --lint exits 5 with "LINT: REFUSED configuration"). Tests that need repository history also fail, because the linked worktree's git directory is not mounted. A supplemental host hand run (darwin-arm64, throwaway HOME and TMPDIR, offline) got 117 packages ok, deskclose ok in 2.7s, and no assertion failure. Its only failure was internal/deskkit, which hit `panic: test timed out after 10m0s` while running TestVerifierAttestationFailures. At 2026-10-24T18:54:15Z the host load average was { 41.40 70.49 65.22 } on 16 cores, and at 18:51:02Z it was { 63.26 89.41 68.89 }. That makes the timeout could-not-check under host overload. The four deskkit tests row 14 names pass in the witness.
- Row 16's witness covers the unmutated run (exit 0). A supplemental hand mutation ran in a throwaway export of this source, outside the home. Changing lanes.go:239 to `if false && pr.Author.ID != self.id {` gives exit 1, with exactly `--- FAIL: TestSelfWithdrawIDPinRejectsLoginOnlyMatch`. Restoring the line gives exit 0. The id half of the authorship pin is load-bearing.
- Row 17 is could-not-run on this host. It is check:ci, and darwin has no `unshare --net` (#1800). It also cannot run in the container lane: it needs repository history, and the linked worktree's git directory is not mounted there. A supplemental host hand run of the exact command gave exit 0 and `summary: 4 corroborated, 0 disproved, 1 unchecked`. The one UNCHECKED entry is the out-of-scope verify-gate-close.yml, which the Expect accepts.
- The host table's Runner cells read `385cb29e5682+dirty`, because the container block above was already in the brief when the host rows ran. The container cells read `385cb29e5682`.

`statusgen verifyrun --check`: 15 pass, 1 fail (row 1), 1 could-not-run (row 17) of 17.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:51, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Row 7 covers the mismatch, and the row 16 mutation shows the comparison is load-bearing.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45 ("verify-desk": "verifier"). Row 10 refuses every other role.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:298 — equals the label the independent server-side guard keys on (verify-gate-close.yml:58). That guard reopens any close not made by an allowlisted `User` sender (verify-gate-close.yml:125-133), and row 13 reads it. Row 11 refuses unlabelled items.

**VERIFY: BLOCKED** — 15 of 17 rows pass in the witness. Row 1 fails only on container-lane environment limits (#4323, principal-only roster, unmounted git directory). Its host hand run is green except for an internal/deskkit timeout under host overload, so row 1 is could-not-check. Row 17 cannot be witnessed in either lane on this host (#1800 for darwin, and the container has no git history); its hand run passes with 4 corroborated, 0 disproved, 1 unchecked. No implementation defect was found.
### Non-implementer verifier re-run (Linux container witness) — VERIFY: FAIL — 2026-10-28 claude-opus-5-5-verifier

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main ee2b42102c5f57e7737379bc88dc5902f0624f83 in the dispatched detached home. The runner is not the implementer. The delivering change, resolved from the forge, is 5f906464a (#1172), a single-parent merge on 2024206eb. The fail-first base is therefore 2024206ebb5e3d51393b3057faa5856d16d4a027.

Two lanes ran, and their `--rows` selections are disjoint and cover the whole table:
- The check:ci rows (1-12, 14, 17) ran in the pinned verify-runner v1.0.64 image (linux/amd64, under emulation) inside a host-opened and host-closed admission bracket. The container settings were:
  - `--network none`, a read-only root, all capabilities dropped and a non-root uid;
  - a read-only mount of a full clone of the source, so rows needing git history can read it;
  - a roster copy as the only credential-free configuration, and no token;
  - GOPROXY=off;
  - GOFLAGS="-mod=readonly -timeout=60m" (disclosed: this raises the per-package test timeout above the default 10m, because of #4323).
- Rows 13, 15 and 16 ran on the darwin-arm64 host (statusgen v1.0.64) with `--fail-first --base 2024206eb`, offline (GOPROXY=off).

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | fail exit=1 sandbox=container-netns | sha256:e16e1b83cb32 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:494a4cf0005b | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:adee83d00f49 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:c0ad790b0c63 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:c6c75b0981e7 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:b49ce507a836 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:dcdad30925a3 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:2c1637204902 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:025ec9924063 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:907f42e08cd2 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:a3376832db02 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:dd64dc8303dd | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:4b2fb1ce0d47 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:575f6ad36d79 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:563d31b7929c73754403bfdfba20b60c82324f2842fcf655a828a13b04cabdfc
Container-Image: sha256:a00e65af51fd8d6d7ddcfd71627486f08d70c7a9bd6bd136f944d1ff526957a0
Verification-Attestation: medici-finance/assay#4737 run=2b82d09c3b3e53701c91768d942efd6f2fff107b5042bafeff915c9eef52eb59 source=ee2b42102c5f57e7737379bc88dc5902f0624f83 brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2b82d09c3b3e53701c91768d942efd6f2fff107b5042bafeff915c9eef52eb59 source=ee2b42102c5f57e7737379bc88dc5902f0624f83 tree=sha256:563d31b7929c73754403bfdfba20b60c82324f2842fcf655a828a13b04cabdfc witness=sha256:f5ecb20743cca40fbe5c478526540b9990dbfda65a91005aba72e68af961f40a opened=2026-10-28T01:32:57Z closed=2026-10-28T01:57:41Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:7de1555df0c2 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=ee2b42102c5f |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=ee2b42102c5f |
| 16 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` | pass exit=0 | sha256:857d2126c21d | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e green rc=0 · head=ee2b42102c5f |
Verification-Attestation: medici-finance/assay#4737 run=2b82d09c3b3e53701c91768d942efd6f2fff107b5042bafeff915c9eef52eb59 source=ee2b42102c5f57e7737379bc88dc5902f0624f83 brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

Row results, observed against each row's Expect:

- Rows 2-12 and 14 pass in the bracketed container witness (`--bracket-digest` verdict=match).
- Row 17 now passes in the container witness, with exit 0. The full clone carries the history this row needs. The earlier lane could not run it from a linked worktree (#4327).
- Row 1 fails in the container witness (exit 1). The deskclose package is ok in that lane. A diagnostic re-run with the same mounts, outside the witness, fails seven packages. Each attribution below is read from that run's output:
  - cmd/deskboard and cmd/deskdispatch exit 6 with "cannot resolve which forge serves example-org/agents: no ASSAY_REPO_FORGES entry names it, and the origin remote's host is absent" (deskdispatch reports the same for its own fixture repo). These tests are not hermetic (#4322).
  - cmd/scanloop: four TestRun_* tests stop at the trust gate, whose read fails with the same "cannot resolve which forge serves" error for a fixture item. Not hermetic (#4322).
  - cmd/deskpreflight sees "statusgen --lint exited 5 … LINT: REFUSED configuration" against the ambient configuration. Not hermetic (#4322).
  - cmd/deskperf: TestV4ReadReportFlow builds deskperf, and the build tries to download modules, which GOPROXY=off refuses ("module lookup disabled by GOPROXY=off"). The test needs the network. That is a lane limit, but not the ambient remote or roster read that #4322 names.
  - internal/deskkit: TestOverrideIdentityResolvesRosterLogin panics with a nil-pointer dereference at scanoverride_identity_test.go:105 (at ee2b421). The container's uid 501 has no passwd entry, so user.Current() returns a nil *user.User with an error, and the skip guard reads u.Username inside its own t.Skipf arguments. The environment triggers it, but the defect is in the test code. The panic kills the package's remaining tests. Before it, TestReviewCallerFlow and TestReviewCallerRollback fail on "pr-monitor: jq not found" from the reviewtest run they start. Row 14's `-run`-filtered invocations never reach the panicking test, which is why row 14 passes.
  - internal/reviewtest: TestReviewDriverParity and TestReviewCallerFaults fail with "pr-monitor: jq not found". The runner image has no jq, so this is a runner-image gap, not a #4322 read.
  - A probe of the same pinned image, run as `--user 501:20`, confirms both conditions: no passwd entry for uid 501, and no jq on PATH.
  - The deskkit nil dereference needs its own bug. Filing it is owed by the desk, because this run's filing budget is exhausted.
- Rows 13 and 15 pass on the host:
  - Row 13 counts 4 matching lines in the verify-gate-close workflow: the comment naming `github.event.sender.type` at line 29, the sender.type read at line 98, and the reopen calls at lines 133 and 299.
  - Row 15 counts self-withdraw 0 + 2 and verify-gate-refire 3 + 2 (inventory + deskclose main), so both totals are at least 1.
- Row 16 passes at head but is **non-discriminating** under fail-first. Its Expect contains "LIVE", so verifyrun selects it as risk-bearing (#3388). At base 2024206eb no TestSelfWithdraw test exists yet, so the command prints "[no tests to run]" and exits 0. The Base cell reads `base=2024206ebb5e green rc=0`, and verifyrun reports "row 16: non-discriminating — green at base 2024206ebb5e and pass at head", folding the run to exit 1.
- A supplemental hand mutation of row 16 earns no acceptance credit. It ran in a throwaway export of this source, outside the home. Changing lanes.go:239 to `if false && pr.Author.ID != self.id {` gives exit 1, with only `--- FAIL: TestSelfWithdrawIDPinRejectsLoginOnlyMatch`. Restoring the line gives exit 0. The control is live; the row as written cannot show it.
- `statusgen verifyrun --check` on the landed brief scores row 1 as its one fail, and scores row 16 as pass. Row 16's non-discrimination comes from the `--fail-first` run's own exit 1, quoted above, not from `--check`.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated at ee2b421 over:
- the deskclose lanes and verbs sources;
- the deskkit trust, roletoken and forgeidentity sources;
- the verify-gate-close workflow.

The values found:
- ident.ID == 0 refusal @ lanes.go:160
- pr.Author.ID != self.id @ lanes.go:239
- roleVerifier = "verifier" @ lanes.go:48
- VerifyGateLabel = "verify-gate" @ trust.go:300
- the "verify-desk": "verifier" binding @ roletoken.go:45
- the workflow label condition 'verify-gate' @ verify-gate-close.yml:58
- modeSelfWithdraw = "self-withdraw" and modeVerifyGateRefire = "verify-gate-refire" @ lanes.go:41-42
- becauseSuperseded = "superseded" and becauseAbandoned = "abandoned" @ lanes.go:52-53
- reasonNotPlanned = "not_planned" @ verbs.go:41

Ranked by blast radius:
1. The authorship id pin (lanes.go:160 and 239). If it is wrong, an App can close a draft it did not open.
2. The verifier role literal.
3. The verify-gate label.
4. The mode names, the --because values and the close reason. These are reversible names and dispositions, and need no derivation.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:53, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Row 7 covers the mismatch, and the supplemental row 16 mutation shows the comparison is load-bearing.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45 ("verify-desk": "verifier"). Row 10 refuses every other role.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:300 — equals the label the independent server-side guard keys on (verify-gate-close.yml:58). That guard reopens any close not made by an allowlisted `User` sender (verify-gate-close.yml:125-133), and row 13 reads it. Row 11 refuses unlabelled items.

Outcome record: a `verify-fail` record for this run (blocker_kind check-definition, blocker_ref #3388, held rows 1 and 16, row_results for all 17 rows) was written, and `deskevidence --outcome-record` (v1.0.64) refused it with exit 5: `` deskevidence: refused: unsupported Context files: declaration tail /`common`/`closeReq` shapes, `applyClose`. `` The writer cannot derive the receipt's input scope from that Context declaration, so no outcome record lands for this run. The refusal is reported as-is; the record was not retried.

**VERIFY: FAIL** — Row 16, the one risk-bearing row, is non-discriminating under fail-first: it is green at the honest base 2024206eb because its tests do not exist there. This is a check-definition defect (#3388 class). No implementation defect was found in the deliverable under verification (the deskclose widened lanes), and the supplemental mutation shows the id pin is live. Row 1 also fails in the container lane: four packages on tests that are not hermetic (#4322), cmd/deskperf on a module download with the network off, internal/reviewtest on the runner image's missing jq, and internal/deskkit on a nil-pointer panic in its own test code. Rows 2-15 and 17 pass in the witness.
### Non-implementer verifier re-run (Linux container witness) — 2026-10-30 claude-opus-5-5-verifier

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main 40925e8233c8a63d70682e77ca333e665f1f955e in the dispatched detached home. The runner is not the implementer. The Verify table is unchanged since the 2026-10-28 run; the brief's only non-Evidence change since then is the Context `files:` reshape (1a52124ab). The delivering change, resolved from the forge, is 5f906464a (#1172, merged 2026-09-16), whose parent is 2024206ebb5e3d51393b3057faa5856d16d4a027; that is the fail-first base.

Two lanes ran, and their `--rows` selections are disjoint and cover the whole table:
- Rows 13, 15 and 16 (class check) ran first on the darwin-arm64 host with the installed statusgen v1.0.66, `--fail-first --base 2024206ebb5e3d51393b3057faa5856d16d4a027`, offline (GOPROXY=off), KUBECONFIG=/dev/null and no forge token in the environment.
- The check:ci rows (1-12, 14, 17) ran afterwards in the released verify-runner v1.0.66 image (linux/arm64, native, statusgen v1.0.66, go1.27.3, git 2.56.0, jq present) inside a host-opened and host-closed admission bracket. The container settings were:
  - `--network none`, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid;
  - the home and its repository's git directory mounted read-only at their own paths, so rows needing git history can read it;
  - a read-only copy of the roster as the only configuration, and no token;
  - GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly (the default 10m per-package test timeout is left unchanged).

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:7de1555df0c2 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40925e8233c8 |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40925e8233c8 |
| 16 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` | pass exit=0 | sha256:948c657ef3a0 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e green rc=0 · head=40925e8233c8 |
Verification-Attestation: medici-finance/assay#4971 run=d566652ef20be049e7fa92c18e222368bd400b8474685ccafab6f34217d9df2a source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | fail exit=1 sandbox=container-netns | sha256:29b7c85b74b0 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:e3bba52a5ea5 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:85b330de75c9 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:b0bcafe7fb30 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:72c2c64a74a6 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:7ce30c071d5b | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:fff936fa5204 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:32c1c73eb39e | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:ffa420a85d69 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:6b4f9f471fff | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:f3bbdf003065 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:8e731d6497ad | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:d7c78482caa4 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:f9dfa9e41f0b | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bf43191871ed5b8d336cf22a4f0f9b2d55cb5f31885efd39246ee31e23b11acc
Container-Image: sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4
Verification-Attestation: medici-finance/assay#4971 run=d566652ef20be049e7fa92c18e222368bd400b8474685ccafab6f34217d9df2a source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d566652ef20be049e7fa92c18e222368bd400b8474685ccafab6f34217d9df2a source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:bf43191871ed5b8d336cf22a4f0f9b2d55cb5f31885efd39246ee31e23b11acc witness=sha256:72db17cd39306ce71816f8af5bef9684455ee8f769775300f589e28dcee64399 opened=2026-10-30T03:07:58Z closed=2026-10-30T03:25:26Z before=receipt after=check-verifier

Row results, observed against each row's Expect:

- Rows 2-12, 14 and 17 pass in the bracketed container witness. `--bracket-digest` reports verdict=match, and the bracket was opened at 03:07:58Z and closed at 03:25:26Z.
- Row 1 fails in the container witness (exit 1). The witness keeps no per-row output (#4335), so a supplemental diagnostic re-ran the row's own command with the same image, mounts and environment, outside the witness. It earns no acceptance credit. That run also exits 1, and the deskclose package is ok in it. Six packages fail, and each attribution below is read from that run's output:
  - cmd/deskinbox: TestParityWalk and TestParityHTMLLoginShapes fail with "jq: error: scan/2 is not defined". The v1.0.66 runner image now ships jq, but at jq-1.6, and scan/2 needs jq 1.7 or later. This is a runner-image gap.
  - cmd/deskperf: TestV4ReadReportFlow builds deskperf, and the build tries to download modules, which GOPROXY=off refuses ("module lookup disabled by GOPROXY=off"). The test needs the network, which this lane withholds.
  - cmd/deskpreflight: TestRealFixtures and TestRealRepo_GitStorageIsOutOfScope see "statusgen --lint exited 5 … LINT: REFUSED configuration" against the ambient configuration. These tests are not hermetic (#4322).
  - cmd/desksourceguard: TestDefaultPlatform reports `derived platform "linux-arm64" is not one desk-tools publishes`. The runner image is published for linux/arm64 only and ran natively, while the test assumes a platform desk-tools publishes.
  - internal/deskkit: TestOverrideIdentityResolvesRosterLogin panics with a nil-pointer dereference at scanoverride_identity_test.go:105 (#4329, open). The container's uid 501 has no passwd entry, and the panic stops the package's remaining tests. Row 14's `-run`-filtered invocations never reach it, which is why row 14 passes.
  - internal/regression: TestReleaseGoCache reports "release cache fixtures: signal: killed" at its 60s fixture bound while the full suite ran in parallel. The output supports a timeout under load and nothing more specific.
  - Compared with the 2026-10-28 run, cmd/deskboard, cmd/deskdispatch, cmd/scanloop and internal/reviewtest are ok in this lane.
- Rows 13 and 15 pass on the host (table above). Supplemental reads of the same files:
  - Row 13 counts 4 matching lines in the verify-gate-close workflow: the comment naming `github.event.sender.type` at line 29, the sender.type read at line 98, and the reopen calls at lines 133 and 299.
  - Row 15 counts self-withdraw 0 + 2 and verify-gate-refire 3 + 2 (inventory + deskclose main), so both totals are at least 1.
- Row 16 passes at head but is **non-discriminating** under fail-first. Its Expect contains "LIVE", so verifyrun selects it as risk-bearing (#3388). At base 2024206eb no TestSelfWithdraw test exists yet (no TestSelfWithdraw test functions there, 7 at head), so the command exits 0 at the base. The Base cell reads `base=2024206ebb5e green rc=0`, and verifyrun reports "row 16: non-discriminating — green at base 2024206ebb5e and pass at head", folding the host run to exit 1.
- A supplemental hand mutation for row 16 earns no acceptance credit. It ran in a throwaway export of this source, outside the home. Unmutated, the row's command exits 0. Changing lanes.go:239 to `if false && pr.Author.ID != self.id {` gives exit 1, with only `--- FAIL: TestSelfWithdrawIDPinRejectsLoginOnlyMatch`. Restoring the line gives exit 0 again. The control is live; the row as written cannot show it.
- `statusgen verifyrun --check` on this brief scores 16 pass and 1 fail (row 1) of 17. It scores row 16 as pass. Row 16's non-discrimination comes from the `--fail-first` run's own exit 1, quoted above, not from `--check`.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated at 40925e8 over:
- the deskclose lanes and verbs sources;
- the deskkit trust, roletoken and forgeidentity sources;
- the verify-gate-close workflow.

The values found:
- ident.ID == 0 refusal @ lanes.go:160
- pr.Author.ID != self.id @ lanes.go:239
- roleVerifier = "verifier" @ lanes.go:48
- VerifyGateLabel = "verify-gate" @ trust.go:300
- the "verify-desk": "verifier" binding @ roletoken.go:45
- the workflow label condition 'verify-gate' @ verify-gate-close.yml:58
- modeSelfWithdraw = "self-withdraw" and modeVerifyGateRefire = "verify-gate-refire" @ lanes.go:41-42
- becauseSuperseded = "superseded" and becauseAbandoned = "abandoned" @ lanes.go:52-53
- reasonNotPlanned = "not_planned" @ verbs.go:41

Ranked by blast radius:
1. The authorship id pin (lanes.go:160 and 239). If it is wrong, an App can close a draft it did not open.
2. The verifier role literal.
3. The verify-gate label.
4. The mode names, the --because values and the close reason. These are reversible names and dispositions, and need no derivation.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:53, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Row 7 covers the mismatch, and the supplemental row 16 mutation shows the comparison is load-bearing.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45 ("verify-desk": "verifier"). Row 10 refuses every other role.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:300 — equals the label the independent server-side guard keys on (verify-gate-close.yml:58). That guard reopens any close not made by an allowlisted `User` sender (verify-gate-close.yml:126-133), and row 13 reads it. Row 11 refuses unlabelled items.

Outcome record: a `verify-fail` record draft for this run was written for the landing writer. It sets blocker_kind check-definition and blocker_ref #3388, holds rows 1 and 16, and gives row_results for all 17 rows.

**VERIFY: FAIL** — Row 16, the one risk-bearing row, is non-discriminating under fail-first: it is green at the honest base 2024206eb because its tests do not exist there. This is a check-definition defect (#3388 class). No implementation defect was found in the deliverable under verification (the deskclose widened lanes), and the supplemental mutation shows the id pin is live. Row 1 also fails in the container lane, on six packages outside deskclose:
- deskinbox, because the runner image's jq-1.6 lacks scan/2;
- deskperf, which needs a module download with the network off;
- deskpreflight, whose tests are not hermetic (#4322);
- desksourceguard, which assumes a published platform the native linux-arm64 lane does not match;
- deskkit, on a nil-pointer panic in its own test code (#4329);
- regression, on a fixture killed under load.

Rows 2-15 and 17 pass.
### Non-implementer verifier re-run (Linux container witness) — VERIFY: FAIL — 2026-11-10 claude-opus-5-5-verifier

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main 612750a12406f19a96a83e6ea7687d794f772f9f in the dispatched detached home. The runner is not the implementer. The Verify table is unchanged since the 2026-10-30 run: the only commit touching this brief since then is 015a1d069, which appended that run's Evidence. No commit since then touches tools/desk/cmd/deskclose or the verify-gate-close workflow. The delivering change, resolved from the forge, is 5f906464a (#1172, merged 2026-09-16), whose parent is 2024206ebb5e3d51393b3057faa5856d16d4a027; that is the fail-first base.

Three runs under one admission (run eb89cec3), with disjoint `--rows` selections that together cover the whole table:
- Rows 13, 15 and 16 (class check) ran on the darwin-arm64 host with the installed statusgen v1.0.81, `--fail-first --base 2024206ebb5e3d51393b3057faa5856d16d4a027`, offline (GOPROXY=off), KUBECONFIG pointed at the null device and no forge token in the environment.
- Bracket 1 ran the check:ci rows (1-12, 14, 17) in the released verify-runner v1.0.81 image (linux/arm64, native, statusgen v1.0.81, git 2.56.0, jq-1.6), pinned by digest, inside a host-opened and host-closed admission bracket. Row 1 hit verifyrun's default 10m runner limit and produced no verdict (could-not-run). Rows 2-12, 14 and 17 from bracket 1 stand.
- Bracket 2 re-ran row 1 alone with `--timeout 45m` and the row's command unchanged, in a fresh bracket with a fresh module cache (same digest).
- Container settings for both brackets:
  - `--network none`, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid;
  - the home and its repository's git directory mounted read-only at their own paths;
  - a read-only roster holding only the verifier's bot slug as the only configuration, and no token;
  - GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, with go's default 10m per-package test timeout unchanged;
  - HOME was a path on the read-only root in bracket 1. In bracket 2 it was a directory on the tmpfs, but the nested read-only roster mount made the runtime create that directory owned by root, so HOME was still unwritable to uid 501. The row 1 diagnostic below shows that.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:7de1555df0c2 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=612750a12406 |
| 16 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` | pass exit=0 | sha256:93b48a89acf0 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e green rc=0 · head=612750a12406 |
Verification-Attestation: medici-finance/assay#5979 run=eb89cec34608bcde633f6dcd949b90fc59c43e0ff2f01dcefed991db8f0ddb00 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

Bracket 1 (rows 1-12, 14, 17):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | could-not-run exit=- sandbox=container-netns — timed out after 10m0s — no verdict was produced | sha256:3651a0d632ef | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:ad8fac74b1be | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:8ccf75509089 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:9f6477f6d00f | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:c832cb5034f1 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:104cd5a3dcac | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:c0c662a291e0 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:01ef8f78b65d | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:395db41f8b6f | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:d208cb912348 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:c2c7be133a31 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:60c58cf854b9 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:eb5f3e4e5e37 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:d4b8b453467a | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5979 run=eb89cec34608bcde633f6dcd949b90fc59c43e0ff2f01dcefed991db8f0ddb00 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=eb89cec34608bcde633f6dcd949b90fc59c43e0ff2f01dcefed991db8f0ddb00 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:55086815850d333b244e3defbd989c724e5b52fba06f157c5a5c53c8f902f185 opened=2026-11-10T06:32:39Z closed=2026-11-10T06:44:15Z before=receipt after=check-verifier

Bracket 2 (row 1, `--timeout 45m`):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | fail exit=1 sandbox=container-netns | sha256:7c4b0b190e5b | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5979 run=eb89cec34608bcde633f6dcd949b90fc59c43e0ff2f01dcefed991db8f0ddb00 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=eb89cec34608bcde633f6dcd949b90fc59c43e0ff2f01dcefed991db8f0ddb00 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:e4a8846b55a369144f989b8427f88937e2475a82d27946e14ff15168f69cc522 opened=2026-11-10T06:44:41Z closed=2026-11-10T07:00:56Z before=receipt after=check-verifier

Row results, observed against each row's Expect:

- Rows 2-12, 14 and 17 pass in bracket 1. That bracket was opened at 06:32:39Z and closed at 06:44:15Z, and `--bracket-digest` reports verdict=match.
- Row 1 is could-not-run in bracket 1: it hit verifyrun's 10m runner limit and produced no verdict. Bracket 1's row 1 cell is superseded by bracket 2.
- Row 1 fails in bracket 2 (exit 1). Bracket 2 was opened at 06:44:41Z and closed at 07:00:56Z, and `--bracket-digest` reports verdict=match. The witness keeps no per-row output (#4335).
- A supplemental diagnostic re-ran row 1's own command (`go build ./... && go test ./...`, go's default per-package timeout) outside the witness, with the same image, mounts and environment as bracket 2. It earns no acceptance credit. It also exits 1. The build succeeds. 121 packages are ok, including cmd/deskclose, and four packages fail. Each attribution below is read from that run's output:
  - cmd/deskinbox: TestParityWalk and TestParityHTMLLoginShapes fail with "jq: error: scan/2 is not defined". The runner image ships jq-1.6, and scan/2 needs jq 1.7 or later. This is a runner-image gap.
  - cmd/deskperf: TestV4ReadReportFlow cannot build deskperf: it failed to initialize the go build cache under the container's tmpfs HOME, with permission denied. The cause is the container's unwritable HOME (see the settings above), not the code.
  - cmd/desksourceguard: TestDefaultPlatform reports `derived platform "linux-arm64" is not one desk-tools publishes`. The runner image ran natively on linux/arm64, and the test assumes a platform that desk-tools publishes.
  - internal/deskkit: TestOverrideIdentityResolvesRosterLogin panics with a nil-pointer dereference at scanoverride_identity_test.go:105 (#4329, open). The container's uid 501 has no passwd entry. The panic stops the package's remaining tests. Row 14's `-run`-filtered invocations never reach it, which is why row 14 passes.
  - None of the four is in deskclose or in the files this brief delivered. Compared with the 2026-10-30 run, cmd/deskpreflight and internal/regression are ok in this lane.
- Rows 13 and 15 pass on the host (table above). Supplemental reads of the same files at 612750a:
  - Row 13 counts 4 matching lines in the verify-gate-close workflow: a comment naming `github.event.sender.type` (line 29), the sender.type read (line 98), and the reopen calls (lines 133 and 299).
  - Row 15 counts self-withdraw at 0 in the inventory and 2 in deskclose main, and verify-gate-refire at 3 and 2. Both totals are at least 1.
- Row 16 passes at head but is **non-discriminating** under fail-first. Its Expect contains "LIVE", so verifyrun selects it as risk-bearing (#3388, open). At base 2024206eb no TestSelfWithdraw test exists: there are 0 TestSelfWithdraw test functions at the base and 7 at head. So the command exits 0 at the base. The Base cell reads `base=2024206ebb5e green rc=0`, and verifyrun reports "row 16: non-discriminating — green at base 2024206ebb5e and pass at head", folding the host run to exit 1.
- A supplemental hand mutation for row 16 earns no acceptance credit. It ran in a throwaway export of this source, outside the home:
  - Unmutated, `go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` exits 0.
  - With lanes.go:239 changed to `if false && pr.Author.ID != self.id {`, it exits 1, with only `--- FAIL: TestSelfWithdrawIDPinRejectsLoginOnlyMatch`.
  - With the line restored, it exits 0 again, and the file is byte-identical to the source.
  - The control is live; the row as written cannot show it.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated at 612750a over the same sources as before:
- the deskclose lanes and verbs sources;
- the deskkit trust, roletoken and forgeidentity sources;
- the verify-gate-close workflow.

None of these files changed in deskclose or the workflow since the 2026-10-30 run. The values found, unchanged in line position:
- ident.ID == 0 refusal @ lanes.go:160
- pr.Author.ID != self.id @ lanes.go:239
- roleVerifier = "verifier" @ lanes.go:48
- VerifyGateLabel = "verify-gate" @ trust.go:300
- the "verify-desk": "verifier" binding @ roletoken.go:45
- the workflow label condition 'verify-gate' @ verify-gate-close.yml:58
- modeSelfWithdraw = "self-withdraw" and modeVerifyGateRefire = "verify-gate-refire" @ lanes.go:41-42
- becauseSuperseded and becauseAbandoned @ lanes.go:52-53
- reasonNotPlanned = "not_planned" @ verbs.go:41

Ranked by blast radius:
1. The authorship id pin (lanes.go:160 and 239). If it is wrong, an App can close a draft it did not open.
2. The verifier role literal.
3. The verify-gate label.
4. The mode names, the --because values and the close reason. These are reversible names and dispositions, and need no derivation.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:53, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Row 7 covers the mismatch, and the supplemental row 16 mutation shows the comparison is load-bearing.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45 ("verify-desk": "verifier"). Row 10 refuses every other role.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:300 — equals the label the independent server-side guard keys on (verify-gate-close.yml:58). That guard reopens any close not made by an allowlisted `User` sender (verify-gate-close.yml:125-133), and row 13 reads it. Row 11 refuses unlabelled items.

Outcome record: a `verify-fail` record for this run was written for the landing writer. It sets blocker_kind check-definition and blocker_ref medici-finance/assay#3388, holds rows 1 and 16, and gives row_results for all 17 rows.

**VERIFY: FAIL** — Row 16, the one risk-bearing row, is non-discriminating under fail-first: it is green at the honest base 2024206eb because its tests do not exist there. This is a check-definition defect (#3388 class). No implementation defect was found in the deliverable under verification (the deskclose widened lanes), and the supplemental mutation shows the id pin is live. Row 1 also fails in the container lane, on four packages outside deskclose:
- deskinbox, because the runner image's jq-1.6 lacks scan/2;
- deskperf, because the container's HOME is unwritable for the build cache;
- desksourceguard, which assumes a published platform the native linux-arm64 lane does not match;
- deskkit, on a nil-pointer panic in its own test code (#4329).

Rows 2-15 and 17 pass (15 of 17).
### Non-implementer verifier re-run (Linux container witness), 2026-11-13, source f9c836b11e

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e in the dispatched detached home (attestation medici-finance/assay#6369, claude-opus-5-5, tier strong). The runner is not the implementer. `deskdispatch --check-verifier` exited 0 before the first row ran. `deskpathguard rederive` reported 17 rows, 0 author-added. The Verify table is unchanged since the 2026-11-10 run: the only commit touching this brief since then is b5781ea19, which appended that run's Evidence. Since then deskclose changed only through 31e0a4d76 (accept a GitLab note link as the human-decided ruling: authority.go, triage.go, main.go, their tests and three mutations.json entries); lanes.go, verbs.go and the verify-gate-close workflow are unchanged. The delivering change, resolved from the forge, is 5f906464a (#1172, merged 2026-09-16), whose parent is 2024206ebb5e3d51393b3057faa5856d16d4a027; that is the fail-first base.

One attempt under one admission (run 8d2792476f67), in two lanes with disjoint `--rows` selections that together cover the whole table:
- Rows 13, 15 and 16 (class check) ran on the darwin-arm64 host from 03:49:24Z to 03:49:31Z with the installed statusgen v1.0.83, `--rows 13,15,16 --fail-first --base 2024206ebb5e3d51393b3057faa5856d16d4a027 --dry-run`, under a minimal PATH, offline (GOPROXY=off), with KUBECONFIG pointed at the null device and no forge credential in the environment. It printed the table and attestation line below, reproduced unchanged; nothing was written to the home.
- The check:ci rows (1-12, 14, 17) ran in the released verify-runner v1.0.83 image (linux/arm64, native, statusgen v1.0.83, go1.27.3, git 2.56.0, jq-1.6), pinned by digest, inside a host-opened and host-closed admission bracket, with `--timeout 45m` and every row's command unchanged. The open step filled a new empty module cache outside the home.
- Container settings:
  - `--network none`, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid (501, with a passwd entry);
  - the home and its repository's git directory mounted read-only at their own paths;
  - a read-only roster holding only the verifier's bot slug, copied into HOME at start, and no credential;
  - HOME, TMPDIR and the build cache on a writable tmpfs;
  - GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, with go's default 10m per-package test timeout unchanged.

Host lane (rows 13, 15, 16):

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:7de1555df0c2 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=f9c836b11e51 |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=f9c836b11e51 |
| 16 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` | pass exit=0 | sha256:94c67605214c | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e green rc=0 · head=f9c836b11e51 output=sha256:7c8216680fba6919441e7a2420fd6fb448105f140640d9a019909d8f3a8a2e3a log=row-000001.log |
Verification-Attestation: medici-finance/assay#6369 run=8d2792476f6711abb20617d8afac6946eec9cd2e3feaf5516e4b275d40f2a0e6 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

Container bracket (rows 1-12, 14, 17):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | fail exit=1 sandbox=container-netns | sha256:36b448d0f936 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:f1010cea3d8e | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:d4b406720cf1 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:967b7faa9ab9 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:cf3efd9d52a6 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:2361ea1fbec3 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:373e15c57d4b | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:43e53f843a8e | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:344e4f43d495 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:a79db6f6ff78 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:9db2c5c6f63c | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:6534fcbf40a7 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:384880941a4e | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:ea4bb55fffcb | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6369 run=8d2792476f6711abb20617d8afac6946eec9cd2e3feaf5516e4b275d40f2a0e6 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=8d2792476f6711abb20617d8afac6946eec9cd2e3feaf5516e4b275d40f2a0e6 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:be2a59455f6d49cb49c09ec697f9c837c1c7ee45160970415b9a9a5d60eea77e opened=2026-11-13T03:50:20Z closed=2026-11-13T03:58:56Z before=receipt after=check-verifier

Row results, observed against each row's Expect:

- Rows 2-12, 14 and 17 pass in the bracket. It was opened at 03:50:20Z and closed at 03:58:56Z, and `--bracket-digest` reports verdict=match.
- Row 1 fails in the bracket (exit 1). The witness keeps no per-row output (#4335).
- A supplemental diagnostic re-ran row 1's own command (`go build ./... && go test ./...`) outside the witness, with the same image, mounts and environment as the bracket. It earns no acceptance credit. It also exits 1. The build succeeds. 123 packages are ok, including cmd/deskclose, internal/deskkit, cmd/deskpreflight and internal/regression, and four packages fail. Each attribution below is read from that run's output:
  - cmd/deskinbox: TestParityWalk and TestParityHTMLLoginShapes fail with "jq: error: scan/2 is not defined". The runner image ships jq-1.6. This is tracked by #4683 (open).
  - cmd/desksourceguard: TestDefaultPlatform reports `derived platform "linux-arm64" is not one desk-tools publishes`. The native linux/arm64 lane is not a platform the test accepts. This is tracked by #4683.
  - cmd/deskperf: TestV4ReadReportFlow cannot build deskperf ("module lookup disabled by GOPROXY=off"). Its build helper resolves the module cache through `go env GOMODCACHE` with an environment that drops GOMODCACHE, so it reads HOME's empty default cache instead of the admitted one. This is tracked by #4683.
  - cmd/deskwt: six tests fail with "could not lock config file …: Read-only file system" or a missing refusal that follows from it. This run's lane pointed GIT_CONFIG_GLOBAL at a read-only file, and those tests write global git config. A second supplemental run of `go test -count=1 ./cmd/deskwt/` in the same image, with that variable unset and the same settings in HOME's git config, is ok. This failure belongs to this run's lane setting, not to the code.
  - None of the four is in deskclose or in the files this brief delivered. Compared with the 2026-11-10 run, internal/deskkit is now ok: the container's uid has a passwd entry in this lane.
- Rows 13 and 15 pass on the host (table above). Supplemental reads of the same files at f9c836b:
  - Row 13 counts 4 matching lines in the verify-gate-close workflow: a comment naming `github.event.sender.type` (line 29), the sender.type read (line 98), and the reopen calls (lines 133 and 299).
  - Row 15 counts self-withdraw at 0 in the inventory and 2 in deskclose main, and verify-gate-refire at 3 and 2. Both totals are at least 1.
- Row 16 passes at head but is **non-discriminating** under fail-first. Its Expect contains "LIVE", so verifyrun selects it as risk-bearing (#3388, open). At base 2024206eb no TestSelfWithdraw test exists: there are 0 TestSelfWithdraw test functions at the base and 7 at head, and the base log reads `ok … deskclose [no tests to run]`. So the command exits 0 at the base. The Base cell reads `base=2024206ebb5e green rc=0`, and verifyrun reports "row 16: non-discriminating — green at base 2024206ebb5e and pass at head", folding the host run to exit 1.
- A supplemental hand mutation for row 16 earns no acceptance credit. It ran in a throwaway export of this source, outside the home:
  - Unmutated, `go test -count=1 -run TestSelfWithdraw ./cmd/deskclose/` exits 0.
  - With lanes.go:239 changed to `if false && pr.Author.ID != self.id {`, it exits 1, with only `--- FAIL: TestSelfWithdrawIDPinRejectsLoginOnlyMatch`.
  - With the line restored, it exits 0 again, and the file is byte-identical to the source.
  - The control is live; the row as written cannot show it.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated at f9c836b over the same sources as before:
- the deskclose lanes and verbs sources;
- the deskkit trust, roletoken and forgeidentity sources;
- the verify-gate-close workflow.

Since the 2026-11-10 run, lanes.go, verbs.go, trust.go, forgeidentity.go and the workflow are unchanged; roletoken.go gained lines below its loop-role table, which keeps its position. The values found, unchanged in line position:
- ident.ID == 0 refusal @ lanes.go:160
- pr.Author.ID != self.id @ lanes.go:239
- roleVerifier = "verifier" @ lanes.go:48
- VerifyGateLabel = "verify-gate" @ trust.go:300
- the "verify-desk": "verifier" binding @ roletoken.go:45
- the workflow label condition 'verify-gate' @ verify-gate-close.yml:58
- modeSelfWithdraw = "self-withdraw" and modeVerifyGateRefire = "verify-gate-refire" @ lanes.go:41-42
- becauseSuperseded and becauseAbandoned @ lanes.go:52-53
- reasonNotPlanned = "not_planned" @ verbs.go:41

Ranked by blast radius:
1. The authorship id pin (lanes.go:160 and 239). If it is wrong, an App can close a draft it did not open.
2. The verifier role literal.
3. The verify-gate label.
4. The mode names, the --because values and the close reason. These are reversible names and dispositions, and need no derivation.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:53, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Row 7 covers the mismatch, and the supplemental row 16 mutation shows the comparison is load-bearing.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45 ("verify-desk": "verifier"). Row 10 refuses every other role.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:300 — equals the label the independent server-side guard keys on (verify-gate-close.yml:58). That guard reopens any close not made by an allowlisted `User` sender (verify-gate-close.yml:125-133), and row 13 reads it. Row 11 refuses unlabelled items.

Outcome record: a `verify-fail` record for this run lands with this Evidence. It sets blocker_kind check-definition and blocker_ref medici-finance/assay#3388, holds rows 1 and 16, gives row_results for all 17 rows, and lists one credited attempt (03:49:24Z to 03:58:56Z, 17 rows).

**VERIFY: FAIL** — Row 16, the one risk-bearing row, is non-discriminating under fail-first: it is green at the honest base 2024206eb because its tests do not exist there. This is a check-definition defect (#3388 class). No implementation defect was found in the deliverable under verification (the deskclose widened lanes), and the supplemental mutation shows the id pin is live. Row 1 also fails in the container lane, on four packages outside deskclose: three runner-lane gaps tracked by #4683 (deskinbox, desksourceguard, deskperf) and deskwt, whose failure this run's read-only global git config caused. Rows 2-15 and 17 pass (15 of 17).

### Non-implementer verifier re-run (Linux container witness), 2026-11-25, source 77ff0f2222

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main 77ff0f2222a28df926c38ad30fea4a368173712e in the dispatched detached home (attestation medici-finance/assay#7713, claude-opus-5-5, tier strong). The runner is not the implementer. `deskdispatch --check-verifier` exited 0 before the first row ran. `deskpathguard rederive` reported 17 rows, 0 author-added. The Verify table is unchanged since the 2026-11-13 run: the only commit touching this brief since then is 19892cd3f4, which appended that run's Evidence. Since then tools/desk/cmd/deskclose changed through 10 non-merge commits from five merged PRs, 18 files in all: read-only role credentials (5a407115ee, medici-finance/assay#5480), receipt rendering (79329e86cf and 49de79bed0, medici-finance/assay#6628), item-reference parsing (323b496869 and 2db09afe96, medici-finance/assay#6653), remote-userinfo redaction (7253745481, medici-finance/assay#6705) and queue-label reconciliation and closure verification (a3b826a4c9, 44b509a752, 4ec3ff1442 and 3d526b2c50, medici-finance/assay#7514). In lanes.go the only change is 49de79bed0, which renders the receipt's item reference through itemRef; no comparison and no risk literal moved. trust.go, roletoken.go and forgeidentity.go are unchanged. The verify-gate-close workflow changed through 8f0f0b9d34 and b20a5b4531, neither part of this brief; the delivering diff 2024206eb..5f906464a touches no workflow file. The delivering change, resolved from the forge, is 5f906464a (#1172, merged 2026-09-16), whose parent is 2024206ebb5e3d51393b3057faa5856d16d4a027; that is the fail-first base.

One attempt under one admission (run 366c0caf094d), in two lanes with disjoint `--rows` selections that together cover the whole table:
- The check:ci rows (1-12, 14, 17) ran first, in the released verify-runner v1.0.94 image (linux/arm64, native, statusgen v1.0.94, go1.27.4, git 2.56.1, jq-1.6), referenced by digest only. That digest equals the one the v1.0.94 release's published image asset names. The run sat inside a host-opened and host-closed admission bracket, with `--timeout 45m` and every row's command unchanged. The open step filled a new empty module cache outside the home.
- Rows 13, 15 and 16 (class check) ran on the darwin-arm64 host after the bracket closed, from 06:00:48Z to 06:01:01Z, with the installed statusgen v1.0.94, `--rows 13,15,16 --fail-first --base 2024206ebb5e3d51393b3057faa5856d16d4a027 --delivering-commit 5f906464ad7e37de2e7e861367fb374cb5214dc6`, offline (GOPROXY=off), with KUBECONFIG pointed at the null device, global git config pointed at the null device, and no forge credential in the environment. verifyrun wrote the host table below itself.
- Container settings:
  - `--network none`, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid (501, with a passwd entry);
  - the home and its repository's git directory mounted read-only at their own paths;
  - a read-only roster copy as the only configuration, and no credential;
  - HOME, TMPDIR and the build cache on a writable tmpfs;
  - GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, global git config pointed at the null device, with go's default 10m per-package test timeout unchanged.

Host lane (rows 13, 15, 16):

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:f0b5c2c2211c | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=77ff0f2222a2 |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=77ff0f2222a2 |
| 16 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` | pass exit=0 | sha256:e685dde9c9bc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e green rc=0 · head=77ff0f2222a2 · delivering=5f906464ad7e output=sha256:9b36321f2f5368d2cfc23d713a278be0eeb5566ee551e5e22f1f102da99f42f1 log=row-000001.log |
Verification-Attestation: medici-finance/assay#7713 run=366c0caf094d3bb09f4b9a8c254503e54144e58c278fd5069735c4ec24e80077 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

Container lane (rows 1-12, 14, 17), the closed witness:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | fail exit=1 sandbox=container-netns | sha256:d5a002e49f0c | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:998536d72a6f | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:a9da5d8b7e62 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:ffa51884bf63 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:187d15c9ca24 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:7770da89d1a0 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:fc65081a8923 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:32c1c73eb39e | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:df21b9881ec2 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:f7273a8ce14b | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:f3bbdf003065 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:31a31c79fe71 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:95f82cc2cf6b | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:3d7786f11975 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7713 run=366c0caf094d3bb09f4b9a8c254503e54144e58c278fd5069735c4ec24e80077 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=366c0caf094d3bb09f4b9a8c254503e54144e58c278fd5069735c4ec24e80077 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:70b765b19bdfa9d7ff991bdbb65e4ba58e61c48cc2f5fc28ee7ecc8560e71ea7 opened=2026-11-25T05:37:54Z closed=2026-11-25T06:00:14Z before=receipt after=check-verifier

Row results, observed against each row's Expect:

- Rows 2-12, 14 and 17 pass in the bracket. It was opened at 05:37:54Z and closed at 06:00:14Z, and `--bracket-digest` reports verdict=match.
- Row 1 fails in the bracket (exit 1). The witness keeps no per-row output (#4335).
- A supplemental diagnostic re-ran row 1's own command (`go build ./... && go test ./...`) outside the witness, with the same image and mounts as the bracket. Unlike an admitted row, it did not install the roster copy into HOME (see the last item below). It earns no acceptance credit. It also exits 1. The build succeeds, 122 packages are ok (cmd/deskclose and internal/deskkit among them), and seven packages fail. Each attribution below is read from that run's output:
  - cmd/deskinbox: TestParityWalk, TestParityHTMLLoginShapes and TestShowScreenOracle fail with "jq: error: scan/2 is not defined". The runner image ships jq-1.6. This is tracked by #4683, and #6547 records it for this lane.
  - cmd/desksourceguard: TestDefaultPlatform reports `derived platform "linux-arm64" is not one desk-tools publishes`. This is tracked by #4683, and #6547 records it for this lane.
  - cmd/deskperf: TestV4ReadReportFlow cannot build deskperf ("module lookup disabled by GOPROXY=off"). This is tracked by #4683, and #6547 records it for this lane.
  - cmd/deskwt: six tests fail with "could not lock config file /dev/null: Permission denied" when they run `git config --global`. The dispatch-declared lane points global git config at the null device, and those tests write global git config. medici-finance/assay#6389 tracks the cause: a deskwt test writes global git config while GIT_CONFIG_GLOBAL is set, so the test is not hermetic. The lane's null-device setting exposes that write; the same failure was recorded on 2026-11-13.
  - internal/forgeservice/auth: TestMutationsShowNestedOutput fails because its Python helper calls `tarfile.extractall(..., filter="data")`, and the runner image's Python 3.11.2 has no such keyword ("TypeError: TarFile.extractall() got an unexpected keyword argument 'filter'"). This is a runner-image gap. medici-finance/assay#7192 tracks the red packages of this offline verify-runner lane, internal/forgeservice/auth among them; the tarfile `filter` keyword is new detail for it.
  - cmd/deskpreflight (TestRealFixtures, TestRealRepo_GitStorageIsOutOfScope, on "statusgen --lint exited 5 … LINT: REFUSED configuration") and cmd/cellctl (TestResetRetentionUsesFilesystemIdentity, on a filesystem free-space floor of the tmpfs) also fail in that diagnostic. The diagnostic did not install the roster copy into HOME as an admitted row does. A second diagnostic, with the roster copied into HOME and more free tmpfs space, runs the three tests: both packages are ok. These two failures belong to the diagnostic, not to the witness.
  - None of these packages is deskclose, and none is in the files this brief delivered.
- Rows 13 and 15 pass on the host (table above). Supplemental reads of the same files at 77ff0f2:
  - Row 13 counts 5 matching lines in the verify-gate-close workflow: a comment naming `github.event.sender.type` (line 38), the sender.type read (line 107), and the reopen calls (lines 142, 316 and 345). That is at least 2.
  - Row 15 counts self-withdraw at 0 in the inventory and 2 in deskclose main, and verify-gate-refire at 3 and 2. Both totals are at least 1.
- Row 16 passes at head but is **non-discriminating** under fail-first. Its Expect contains "LIVE", so verifyrun selects it as risk-bearing (#3388, open). At base 2024206eb no TestSelfWithdraw test exists: there are 0 TestSelfWithdraw test functions at the base and 8 at head, and the retained base log reads `ok … deskclose … [no tests to run]`. So the command exits 0 at the base. The Base cell reads `base=2024206ebb5e green rc=0 · head=77ff0f2222a2 · delivering=5f906464ad7e`, and verifyrun reports "row 16: non-discriminating — green at base 2024206ebb5e and pass at head", folding the host run to exit 1.
- A supplemental hand mutation for row 16 earns no acceptance credit. It ran in a throwaway export of this source, outside the home:
  - With lanes.go:239 changed to `if false && pr.Author.ID != self.id {`, `go test ./cmd/deskclose/... -run TestSelfWithdraw -count=1` exits 1, with only `--- FAIL: TestSelfWithdrawIDPinRejectsLoginOnlyMatch`.
  - With the line restored, it exits 0.
  - The control is live; the row as written cannot show it.
- `statusgen verifyrun --check` on the edited brief scores row 1 as its one fail and row 16 as pass (16 pass, 1 fail of 17). Row 16's non-discrimination comes from the `--fail-first` run's own exit 1, quoted above, not from `--check`.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated at 77ff0f2 over the same sources as before:
- the deskclose lanes and verbs sources;
- the deskkit trust, roletoken and forgeidentity sources;
- the verify-gate-close workflow.

The values found, unchanged in line position in the Go sources; the workflow's lines moved with its two later commits:
- ident.ID == 0 refusal @ lanes.go:160
- pr.Author.ID != self.id @ lanes.go:239
- roleVerifier = "verifier" @ lanes.go:48
- VerifyGateLabel = "verify-gate" @ trust.go:300
- the "verify-desk": "verifier" binding @ roletoken.go:45
- the workflow label condition 'verify-gate' @ verify-gate-close.yml:67
- modeSelfWithdraw = "self-withdraw" and modeVerifyGateRefire = "verify-gate-refire" @ lanes.go:41-42
- becauseSuperseded and becauseAbandoned @ lanes.go:52-53
- reasonNotPlanned = "not_planned" @ verbs.go:41

Ranked by blast radius:
1. The authorship id pin (lanes.go:160 and 239). If it is wrong, an App can close a draft it did not open.
2. The verifier role literal.
3. The verify-gate label.
4. The mode names, the --because values and the close reason. These are reversible names and dispositions, and need no derivation.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:53, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Row 7 covers the mismatch, and the supplemental row 16 mutation shows the comparison is load-bearing.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45 ("verify-desk": "verifier"). Row 10 refuses every other role.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:300 — equals the label the independent server-side guard keys on (verify-gate-close.yml:67). That guard reopens any close not made by an allowlisted `User` sender (verify-gate-close.yml:134-142), and row 13 reads it. Row 11 refuses unlabelled items.

Outcome record: a `verify-fail` record for this run lands with this Evidence. It sets blocker_kind check-definition and blocker_ref medici-finance/assay#3388, holds rows 1 and 16, gives row_results for all 17 rows, and lists one credited attempt (05:37:54Z to 06:01:01Z, 17 rows).

**VERIFY: FAIL** — Row 16, the one risk-bearing row, is non-discriminating under fail-first: it is green at the honest base 2024206eb because its tests do not exist there. This is a check-definition defect (#3388 class). No implementation defect was found in the deliverable under verification (the deskclose widened lanes), and the supplemental mutation shows the id pin is live. Row 1 also fails in the container lane, on packages outside deskclose: three runner-lane gaps tracked by #4683 (deskinbox, desksourceguard, deskperf), a runner-image Python gap in forgeservice/auth (medici-finance/assay#7192), and deskwt, whose non-hermetic global git config write fails under the lane's null-device global config (medici-finance/assay#6389). This FAIL is the same state medici-finance/assay#6382 records from the 2026-11-13 run. Rows 2-15 and 17 pass (15 of 17).
### Non-implementer verifier re-run (Linux container witness), 2026-12-01, source afc01d2f9a

Context: gate: model; risk: regulatory no, customer no, irreversible no, sensitive-data no. Verified against merged main afc01d2f9a2450a9ae6bbafa67fe36e7640178ff in the dispatched detached home (attestation medici-finance/assay#7954, claude-opus-5-5, tier strong). The runner is not the implementer. `deskdispatch --check-verifier` exited 0 before the first row ran. `deskpathguard rederive` reported 17 rows, 0 author-added, every row from the base. Since the 2026-11-25 run the Verify table was repaired after merge, in dd00cdc5b2 and 38267e4575 (version 2 to 3): row 1 now builds and tests only cmd/deskclose and internal/deskkit, with `-timeout 5m`, and row 16 now runs only TestSelfWithdrawIDPinRejectsLoginOnlyMatch and requires its PASS line. The other commits to this brief since then are the Evidence landings 4ada61543a and 157eadcc30. tools/desk/cmd/deskclose is unchanged since 77ff0f2222. Of trust.go, roletoken.go, forgeidentity.go and the verify-gate-close workflow, only roletoken.go changed (135d167399, a doc-comment edit with no code change). The delivering change is 5f906464a (medici-finance/assay#1172), whose parent 2024206ebb5e3d51393b3057faa5856d16d4a027 is the fail-first base.

One attempt under one admission (run 380e83722e35), in two lanes with disjoint `--rows` selections that together cover the whole table:
- The check:ci rows (1-12, 14, 17) ran first, in the verify-runner v1.0.96 image (linux/arm64, statusgen v1.0.96, go1.27.4, git 2.56.1, jq-1.6), referenced by digest only, under docker on OrbStack (Docker Engine 29.8.2) on the darwin-arm64 host. The bracket opened on the host at 02:36:10Z, the container ran from 02:36:39Z to 02:42:54Z with `--timeout 45m` and every row's command unchanged, and the bracket closed on the host at 02:43:15Z. The open step filled a new empty module cache outside the home.
- Container settings: `--network none`, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid (501, with a passwd entry); the home and its repository's git directory mounted read-only at their own paths; the receipt, the module cache and a roster copy mounted read-only, and no credential; HOME, TMPDIR and the build cache on a writable tmpfs; GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly; global git config and KUBECONFIG pointed at the null device.
- Rows 13, 15 and 16 (class check) ran on the darwin-arm64 host after the bracket closed, from 02:46:33Z to 02:46:44Z, with the installed statusgen v1.0.96, `--rows 13,15,16 --fail-first --base 2024206ebb5e3d51393b3057faa5856d16d4a027 --delivering-commit 5f906464ad7e37de2e7e861367fb374cb5214dc6`, offline (GOPROXY=off), with KUBECONFIG and global git config pointed at the null device and no forge credential in the environment. verifyrun wrote the host table below itself.

Closed container witness (bytes as closed, `--bracket-digest` verdict=match):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./cmd/deskclose ./internal/deskkit && go test -count=1 -timeout 5m ./cmd/deskclose ./internal/deskkit` | fail exit=1 sandbox=container-netns | sha256:e7488a7bbb9d | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:f575d5b29057 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:6538cb8b277c | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:d809af972261 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:9490b2035ac5 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:104cd5a3dcac | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:351d5a217a1b | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:36d0e4fe8170 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:2570b7355dd8 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:0e71956347ff | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:3c40c35f4305 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:31a31c79fe71 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:d3ce28cc1be2 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:7ff5a62a170c | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:1fc3789db683ef830a08b305c7d0f0d2c8f594b89bc29c40177e387cde2e231e
Container-Image: sha256:5cc2c4576396265dd709999e3d87a8293a6b2192816ba53d5efc15b1d1092228
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7954 run=380e83722e358ba45dea332d53c8adad15f8de5bcee0b9a12c0977a429ca1783 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=380e83722e358ba45dea332d53c8adad15f8de5bcee0b9a12c0977a429ca1783 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff tree=sha256:1fc3789db683ef830a08b305c7d0f0d2c8f594b89bc29c40177e387cde2e231e witness=sha256:ebcb2168940160f8a9bedaeb4be50dfc374fd3c17bba1c37732e2dcaba12d82b opened=2026-12-01T02:36:10Z closed=2026-12-01T02:43:15Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:f0b5c2c2211c | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=afc01d2f9a24 |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=afc01d2f9a24 |
| 16 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -C tools/desk -v -count=1 -timeout 5m -run '^TestSelfWithdrawIDPinRejectsLoginOnlyMatch$' ./cmd/deskclose > "$o" && grep -F -- '--- PASS: TestSelfWithdrawIDPinRejectsLoginOnlyMatch ' "$o")` | pass exit=0 | sha256:fa8649658432 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e red rc=1 · head=afc01d2f9a24 · delivering=5f906464ad7e output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
Verification-Attestation: medici-finance/assay#7954 run=380e83722e358ba45dea332d53c8adad15f8de5bcee0b9a12c0977a429ca1783 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

Row results, observed against each row's Expect:

- Rows 2-12, 14 and 17 pass in the bracket. `--bracket-digest` reports verdict=match for the closed witness (sha256:ebcb21689401).
- Row 1 fails in the bracket (exit 1, Expect exit 0). The witness keeps no per-row output (#4335), so it does not record which package or test failed, or whether the 5m test timeout fired.
- A supplemental diagnostic earns no acceptance credit. It re-ran row 1's exact command outside the witness, in the same image with the same mounts and the roster copy installed in HOME, from about 02:43Z to 02:48Z. It exits 0: cmd/deskclose is ok in 0.283s and internal/deskkit is ok in 269.067s, about 90% of the row's 5m package timeout. During the admitted row 1, this verifier's own supplemental go test runs for row 16 (below) were running on the same host. A deskkit timeout under that load is the likely cause of the admitted exit 1, but it is not proven, because no test name or timeout panic was captured. The same budget class is recorded for another brief in medici-finance/assay#7027 (desk-tools/21 row 12: deskkit at 265.671s of a 300s budget). No open issue tracks this row's timeout budget.
- Rows 13 and 15 pass on the host (table above). Supplemental reads of the same files at afc01d2:
  - Row 13 counts 5 matching lines in the verify-gate-close workflow: a comment naming `github.event.sender.type` (line 38), the sender.type read (line 107), and the reopen calls (lines 142, 316 and 345). That is at least 2.
  - Row 15 counts self-withdraw at 0 in the inventory and 2 in deskclose main, and verify-gate-refire at 3 and 2. Both totals are at least 1.
- Row 16 passes at head and is discriminating under fail-first. verifyrun reports "row 16: fail-first — red at base 2024206ebb5e, pass at head". At the base there are 0 TestSelfWithdraw test functions (8 at head), so the command finds no PASS line and exits 1. The retained base log is empty, and the Base cell's output digest is that of empty output. The repaired row no longer shows the non-discrimination the earlier runs recorded (medici-finance/assay#3388 class).
- A supplemental hand mutation for row 16 earns no acceptance credit. It ran in a throwaway export of this source, outside the home:
  - With lanes.go:239 changed to `if false && pr.Author.ID != self.id {`, row 16's exact command exits 1. TestSelfWithdrawIDPinRejectsLoginOnlyMatch fails on its "login matches, id does not" subtest, and its "roster pins no id for the role" subtest passes.
  - With the line restored, byte-identical to the source, it exits 0 and prints the PASS line.
- Credit: `statusgen verifyrun --bracket-digest --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff` on the closed witness file printed `credit=could-not-check` ("--credit needs a --witness file inside a git work tree"). Run on the edited brief before landing, it printed `credit=not-credited` for this bracket ("provenance: L1481 differs from HEAD; an uncommitted line has no author").
- `statusgen verifyrun --check` on the edited brief scores 16 pass, 1 fail, 0 could-not-run/missing (of 17 Verify rows); the one fail is row 1.

#### Risk-bearing values (enumerate, rank, derive)

Enumerated at afc01d2 over the same sources as before:
- the deskclose lanes and verbs sources;
- the deskkit trust, roletoken and forgeidentity sources;
- the verify-gate-close workflow.

The values found, all at the same lines as at 77ff0f2:
- ident.ID == 0 refusal @ lanes.go:160
- pr.Author.ID != self.id @ lanes.go:239
- roleVerifier = "verifier" @ lanes.go:48
- VerifyGateLabel = "verify-gate" @ trust.go:300
- the "verify-desk": "verifier" binding @ roletoken.go:45
- the workflow label condition 'verify-gate' @ verify-gate-close.yml:67
- modeSelfWithdraw = "self-withdraw" and modeVerifyGateRefire = "verify-gate-refire" @ lanes.go:41-42
- becauseSuperseded and becauseAbandoned @ lanes.go:52-53
- reasonNotPlanned = "not_planned" @ verbs.go:41

Ranked by blast radius:
1. The authorship id pin (lanes.go:160 and 239). If it is wrong, an App can close a draft it did not open.
2. The verifier role literal.
3. The verify-gate label.
4. The mode names, the --because values and the close reason. These are reversible names and dispositions, and need no derivation.

RISK-VALUE: DERIVED — ident.ID == 0 refusal @ lanes.go:160 (+ pr.Author.ID != self.id @ lanes.go:239) — 0 is the roster's "unpinned" sentinel (forgeidentity.go:53, "0 when unpinned"). Refusing 0 means a login-only match can never pass. Rows 7 and 16 cover the mismatch; row 16 is red at the base and green at head, and the supplemental mutation of line 239 reddens it.
RISK-VALUE: DERIVED — roleVerifier = "verifier" @ lanes.go:48 — equals the verify-desk loop's role binding at roletoken.go:45 ("verify-desk": "verifier"). Row 10 refuses every other role.
RISK-VALUE: DERIVED — VerifyGateLabel = "verify-gate" @ trust.go:300 — equals the label the independent server-side guard keys on (verify-gate-close.yml:67). That guard reopens any close not made by an allowlisted `User` sender (verify-gate-close.yml:134-142), and row 13 reads it. Row 11 refuses unlabelled items.

Outcome record: a `verify-fail` record for this run is written for the landing writer. It sets blocker_kind unknown (the witness does not record row 1's cause), holds row 1, gives row_results for all 17 rows, and lists one uncredited attempt (02:35:50Z to 02:46:44Z, 17 rows, not-credited).

**VERIFY: FAIL** — Row 1 exits 1 in the closed container bracket, and the witness does not record why. A supplemental re-run of the same command in the same image passes, with internal/deskkit at 269s of its 5m timeout; a timeout under host load is the likely cause, but it is not proven. Rows 2-17 pass (16 of 17), including risk-bearing row 16, which the repaired table makes discriminating under fail-first. No implementation defect was found in the deskclose widened lanes, and the supplemental mutation shows the id pin is live.
#### Credit, read after landing (2026-12-01)

On a clean checkout of this Evidence branch at commit 885bcc746f, where the verifier App's landing commit carries the bracket lines, `statusgen verifyrun --bracket-digest --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff` printed `credit=credited` for this run's bracket (the bracket line at L1500, witness sha256:ebcb21689401, verdict=match). The not-credited reading quoted above was taken before landing, on the uncommitted edit, whose lines had no author yet. That reading is superseded: this run's one attempt is credited, and its outcome record lists the attempt as credited. The credit covers the bracket rows (1-12, 14 and 17) and does not change row 1's fail result or the fail verdict above.

### Verification 2026-12-03 (claude-opus-5-5, non-implementer, attestation medici-finance/assay#8249, tier strong) at merged main 8d4c6d5088dd

Admitted run 5aca78815e4d at Source 8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb, statusgen and desk tools v1.0.97, darwin-arm64 host. deskdispatch --check-verifier exited 0 before the first row and again before this hand-back. deskpathguard rederive found 17 rows, 0 author-added, all from-base. The Verify table (version 3) is unchanged since the previous run at afc01d2f9a. The only deskclose change since then is the legacy decision-needed label counted as a pending decision (medici-finance/assay#8241), which moves none of this brief's risk literals.

One attempt, run as a disjoint mixed assembly:
- Rows 1-12, 14 and 17 ran in one closed container-netns admission bracket: verify-runner v1.0.97 image sha256:06f160b2470a, docker --network none --read-only --cap-drop ALL on OrbStack, opened 14:22:50Z, closed 14:29:36Z. bracket-digest verdict=match, witness sha256:340c67a51320.
- Rows 13, 15 and 16 ran on the host with verifyrun --rows 13,15,16 --fail-first --base 2024206ebb5e --delivering-commit 5f906464ad7e, from 14:29:48Z to 14:30:01Z.

Closed container witness (verbatim):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./cmd/deskclose ./internal/deskkit && go test -count=1 -timeout 5m ./cmd/deskclose ./internal/deskkit` | fail exit=1 sandbox=container-netns | sha256:5e2073d3e41e | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:ad8fac74b1be | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:ffc55a8d7c16 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:56d4706d94fc | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:4da15817671b | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:9207d3c84e0f | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:373e15c57d4b | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:58bee5b7c192 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:344e4f43d495 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:a79db6f6ff78 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:de549919b4aa | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:fa59422f7269 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:abf0aa0fa74b | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:8696a0fee211 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:0bdb76c1fe1b07dea6094cc1c7c8ff609aee3c3c6330fba9a62bfe3dba622ca6
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8249 run=5aca78815e4d12d59d55f4b64f6170aeb1ecc920e3fd608762ee9c31cc4c7158 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5aca78815e4d12d59d55f4b64f6170aeb1ecc920e3fd608762ee9c31cc4c7158 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb tree=sha256:0bdb76c1fe1b07dea6094cc1c7c8ff609aee3c3c6330fba9a62bfe3dba622ca6 witness=sha256:340c67a513208472165c2327211db220005d1a12548ab647330276961d8636a9 opened=2026-12-03T14:22:50Z closed=2026-12-03T14:29:36Z before=receipt after=check-verifier

Host rows (verbatim verifyrun table). verifyrun printed "row 16: fail-first — red at base 2024206ebb5e, pass at head".

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:f0b5c2c2211c | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=8d4c6d5088dd |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=8d4c6d5088dd |
| 16 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -C tools/desk -v -count=1 -timeout 5m -run '^TestSelfWithdrawIDPinRejectsLoginOnlyMatch$' ./cmd/deskclose > "$o" && grep -F -- '--- PASS: TestSelfWithdrawIDPinRejectsLoginOnlyMatch ' "$o")` | pass exit=0 | sha256:fa8649658432 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e red rc=1 · head=8d4c6d5088dd · delivering=5f906464ad7e output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
Verification-Attestation: medici-finance/assay#8249 run=5aca78815e4d12d59d55f4b64f6170aeb1ecc920e3fd608762ee9c31cc4c7158 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

Row results against Expect:
- Row 1 (check:ci): FAIL, exit 1 in the bracket (expected exit 0). The witness keeps no per-row output. A supplemental re-run with no acceptance credit used the exact row 1 command in the same image and mounts, from 14:30:12Z to 14:35:08Z. It exited 0: cmd/deskclose ok in 0.412s and internal/deskkit ok in 254.303s, against the row's 5m -timeout. Host load average from other sessions was about 12-14. No other verifier work overlapped the admitted row. A load-induced timeout is likely but unproven, so blocker_kind is unknown. The budget class is tracked on medici-finance/assay#8186, where this instance is recorded. The earlier container-lane red on this row is medici-finance/assay#6382.
- Rows 2-12 (the deskclose suite, plus the positive and negative tests for self-withdraw and verify-gate-refire): pass, exit 0.
- Row 13 (server-side guard grep): pass, exit 0.
- Row 14 (ReopenIssue pinned on both backends; GitHub and GitLab golden and coverage tests): pass, exit 0 on every chained command.
- Row 15 (both new modes named in the usage text and inventory): pass, exit 0.
- Row 16 (risk-bearing, check +mutation): pass at head, exit 0. Under fail-first it is red at base 2024206ebb5e (rc=1, empty output) and passes at head with delivering commit 5f906464ad7e, so the row discriminates.
- Row 17 (consumers routing claims): pass, exit 0.
16 of 17 rows pass.

Risk-bearing values:
- ENUMERATE (at observed Source 8d4c6d5088dd):
  1. self-withdraw id-pin comparison pr.Author.ID != self.id, tools/desk/cmd/deskclose/lanes.go:239;
  2. unpinned-identity refusal ident.ID == 0, lanes.go:160 (forgeidentity.go:53 documents that 0 means unpinned);
  3. roleVerifier = "verifier", lanes.go:48, against the role map entry "verify-desk": "verifier" at tools/desk/internal/deskkit/roletoken.go:45;
  4. VerifyGateLabel = "verify-gate", tools/desk/internal/deskkit/trust.go:300, against the workflow label condition at .github/workflows/verify-gate-close.yml:67;
  5. the server-side guard's sender.type check (verify-gate-close.yml:38 and :107) and its issue reopen steps (:142, :316, :345);
  6. mode names self-withdraw and verify-gate-refire, lanes.go:41-42;
  7. becauseSuperseded and becauseAbandoned, lanes.go:52-53;
  8. reasonNotPlanned = "not_planned", tools/desk/cmd/deskclose/verbs.go:41.
- RANK: 1 > 2 > 3 > 4 > 5 > 6 > 7 > 8. The authorship pin and the unpinned refusal decide who may close. The role and label literals decide the re-fire lane. The rest are names.
- DERIVE (top three):
RISK-VALUE: self-withdraw authorship pin = pr.Author.ID != self.id (lanes.go:239), with ident.ID == 0 refused (lanes.go:160) — DERIVED (row 16 red at base 2024206ebb5e, pass at head; row 7 pass)
RISK-VALUE: verifier role = "verifier" (lanes.go:48) = roletoken.go:45 "verify-desk": "verifier" — DERIVED (rows 9 and 10 pass)
RISK-VALUE: verify-gate label = "verify-gate" (trust.go:300) = verify-gate-close.yml:67 condition, guard reopens at :142 — DERIVED (rows 11 and 13 pass)

Attempts: attempt 1 started 2026-12-03T14:22:37Z, finished 2026-12-03T14:30:01Z, rows_run 17. Disposition: uncredited, reason credit-unchecked. bracket-digest --credit on the closed witness file printed credit=could-not-check because the witness is not inside a git work tree. The final container bracket does NOT yet read credit=credited. After this block lands, re-run --credit on the landed Evidence. If it prints credit=credited, the disposition becomes credited.

Credit, read after landing (2026-12-03): `statusgen verifyrun --bracket-digest --witness docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md --credit --source 8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb` on the landed brief at 6591626cf9bb prints bracket=L1589 verdict=match credit=credited, so the attempt's disposition is credited.

Supplemental, with no acceptance credit: one diagnostic re-run of row 1 (above). A supplemental grep-count command for rows 13 and 15 was refused by a client-side guard and was not retried. verifyrun's row results for 13 and 15 stand.

**VERIFY: FAIL** row 1 exit 1 in the admitted container bracket (cause unproven; a supplemental re-run was green, with internal/deskkit at 254s of its 5m budget); rows 2-17 pass

### Verification 2026-12-04 (claude-opus-5-5, non-implementer, attestation medici-finance/assay#8386, tier strong) at merged main 58593eebcda9

Admitted run 77c28c8d0c7e at Source 58593eebcda97aa13a104b9479a41e03b538007c, statusgen and desk tools v1.0.97, darwin-arm64 host. deskdispatch --check-verifier exited 0 before the first row and again before this hand-back. deskpathguard rederive found 17 rows, 0 author-added, all from-base. The Verify table (version 3) is unchanged since the previous run at 8d4c6d5088dd, and no commit since then touches tools/desk/cmd/deskclose, the verify-gate-close workflow, the forge-gitlab inventory, or the deskkit trust, roletoken and forgeidentity sources.

One attempt for credit, run as a disjoint mixed assembly (host rows first, container bracket last):
- Rows 13, 15 and 16 ran on the host with verifyrun --rows 13,15,16 --fail-first --base 2024206ebb5e --delivering-commit 5f906464ad7e, from 11:27:33Z to 11:27:47Z.
- Rows 1-12, 14 and 17 ran in one closed container-netns admission bracket: verify-runner v1.0.97 image sha256:06f160b2470a run natively on arm64, docker --network none --read-only --cap-drop ALL on OrbStack, opened 11:28:20Z, closed 11:43:30Z. bracket-digest verdict=match, witness sha256:4bb3b2a7995c.

Closed container witness (verbatim):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./cmd/deskclose ./internal/deskkit && go test -count=1 -timeout 5m ./cmd/deskclose ./internal/deskkit` | pass exit=0 sandbox=container-netns | sha256:1933c22d6629 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:99c901dbca94 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:6083840bd1b2 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:ffa51884bf63 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:a8b010bbc05d | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:0e5616d8a4ae | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:89ae07da2aa3 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:43e53f843a8e | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:2570b7355dd8 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:128395210b2a | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:3c40c35f4305 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:95fae5ae2783 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:6f571788f0c8 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:a99797f73db2 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:a2dec7d7c19bf52b190afe185903683c87218d292750ef91bc71f359ee0c6a6b
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8386 run=77c28c8d0c7e63f73ca2dca77d82fbb0734510e7cf37fc2fe471c5ad6f00ba4f source=58593eebcda97aa13a104b9479a41e03b538007c brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=77c28c8d0c7e63f73ca2dca77d82fbb0734510e7cf37fc2fe471c5ad6f00ba4f source=58593eebcda97aa13a104b9479a41e03b538007c tree=sha256:a2dec7d7c19bf52b190afe185903683c87218d292750ef91bc71f359ee0c6a6b witness=sha256:4bb3b2a7995c30c847bd4271855fb88495a0d167b7e90e598eb1da4a3caa8998 opened=2026-12-04T11:28:20Z closed=2026-12-04T11:43:30Z before=receipt after=check-verifier

Host rows (verbatim verifyrun table). verifyrun printed "row 16: fail-first — red at base 2024206ebb5e, pass at head".

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:f0b5c2c2211c | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=58593eebcda9 |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=58593eebcda9 |
| 16 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -C tools/desk -v -count=1 -timeout 5m -run '^TestSelfWithdrawIDPinRejectsLoginOnlyMatch$' ./cmd/deskclose > "$o" && grep -F -- '--- PASS: TestSelfWithdrawIDPinRejectsLoginOnlyMatch ' "$o")` | pass exit=0 | sha256:fa8649658432 | 2026-12-04 | assay-verifier-app[bot] @ 58593eebcda9 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e red rc=1 · head=58593eebcda9 · delivering=5f906464ad7e output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
Verification-Attestation: medici-finance/assay#8386 run=77c28c8d0c7e63f73ca2dca77d82fbb0734510e7cf37fc2fe471c5ad6f00ba4f source=58593eebcda97aa13a104b9479a41e03b538007c brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-5 tier=strong

Row results against Expect:
- Row 1 (check:ci): pass, exit 0 in the bracket. This run waited for host load to fall (1-minute load about 18 at bracket start, down from 37) before starting the container. The row's earlier container reds stay tracked on medici-finance/assay#8186 and medici-finance/assay#6382.
- Rows 2-12 (the deskclose suite, plus the positive and negative tests for self-withdraw and verify-gate-refire): pass, exit 0.
- Row 13 (server-side guard grep): pass, exit 0.
- Row 14 (ReopenIssue pinned on both backends; GitHub and GitLab golden and coverage tests): pass, exit 0 on every chained command.
- Row 15 (both new modes named in the usage text and inventory): pass, exit 0.
- Row 16 (risk-bearing, check +mutation): pass at head, exit 0. Under fail-first it is red at base 2024206ebb5e (rc=1, empty output) and passes at head with delivering commit 5f906464ad7e, so the row discriminates.
- Row 17 (consumers routing claims): pass, exit 0.
17 of 17 rows pass.

Risk-bearing values:
- ENUMERATE (at observed Source 58593eebcda9, line numbers re-read this run):
  1. self-withdraw id-pin comparison pr.Author.ID != self.id, tools/desk/cmd/deskclose/lanes.go:239;
  2. unpinned-identity refusal ident.ID == 0, lanes.go:160 (forgeidentity.go:53 documents that 0 means unpinned);
  3. roleVerifier = "verifier", lanes.go:48, against the role map entry "verify-desk": "verifier" at tools/desk/internal/deskkit/roletoken.go:45;
  4. VerifyGateLabel = "verify-gate", tools/desk/internal/deskkit/trust.go:300, against the workflow label condition at .github/workflows/verify-gate-close.yml:67;
  5. the server-side guard's sender.type check (verify-gate-close.yml:38 and :107) and its issue reopen steps (:142, :316, :345);
  6. mode names self-withdraw and verify-gate-refire, lanes.go:41-42;
  7. becauseSuperseded and becauseAbandoned, lanes.go:52-53;
  8. reasonNotPlanned = "not_planned", tools/desk/cmd/deskclose/verbs.go:41.
- RANK: 1 > 2 > 3 > 4 > 5 > 6 > 7 > 8. The authorship pin and the unpinned refusal decide who may close. The role and label literals decide the re-fire lane. The rest are names.
- DERIVE (top three):
RISK-VALUE: self-withdraw authorship pin = pr.Author.ID != self.id (lanes.go:239), with ident.ID == 0 refused (lanes.go:160) — DERIVED (row 16 red at base 2024206ebb5e, pass at head; row 7 pass)
RISK-VALUE: verifier role = "verifier" (lanes.go:48) = roletoken.go:45 "verify-desk": "verifier" — DERIVED (rows 9 and 10 pass)
RISK-VALUE: verify-gate label = "verify-gate" (trust.go:300) = verify-gate-close.yml:67 condition, guard reopens at :142 — DERIVED (rows 11 and 13 pass)

Attempts:
- Attempt 1 started 2026-12-04T11:26:30Z, finished 2026-12-04T11:27:10Z, rows_run 3. A verifyrun --dry-run of host rows 13, 15 and 16 executed those rows without writing the brief. Disposition: discarded, superseded by attempt 2.
- Attempt 2 started 2026-12-04T11:27:33Z, finished 2026-12-04T11:43:30Z, rows_run 17 (host rows, then the container bracket). Disposition: uncredited, reason credit-unchecked. bracket-digest --credit on the closed witness file printed verdict=match credit=could-not-check because the witness is not inside a git work tree. After this block lands, re-run --credit on the landed Evidence. If it prints credit=credited, the disposition becomes credited.

No supplemental runs.

**VERIFY: PASS** 17 of 17 rows pass at merged main 58593eebcda9 (container bracket rows 1-12, 14, 17; host rows 13, 15, 16 with row 16 red at base and green at head); credit to be read after landing

### Verification 2026-12-22 (claude-opus-5-6, non-implementer, attestation medici-finance/assay#9497, tier strong) at merged main e1f7e539e2ba

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./cmd/deskclose ./internal/deskkit && go test -count=1 -timeout 5m ./cmd/deskclose ./internal/deskkit` | fail exit=1 sandbox=container-netns | sha256:b2355cac6607 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskclose/... -count=1` | pass exit=0 sandbox=container-netns | sha256:ccb5a9c715d4 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawSucceedsOnOwnDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:514700649e07 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonAuthor -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:0b3a2e4491ec | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesNonDraft -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:99ddf6dbf1f8 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawRefusesDecisionLabelled -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:939d3eb2ef6d | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIDPinRejectsLoginOnlyMatch -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:e7594dc21cab | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskclose/... -run TestSelfWithdrawIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:e2f85ee6ad61 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireSucceedsAsVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:3b71bcc24564 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesNonVerifier -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:d7ac6acbe99f | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireRefusesUnlabelledItem -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:91293a673a3b | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test ./cmd/deskclose/... -run TestVerifyGateRefireIgnoresUnsignedRuling -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:c5fc77c90801 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./internal/deskkit/ -run TestReopenIssueOpBothBackends -count=1 -v && go test ./internal/deskkit/ -run TestForgeGithubGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabGolden -count=1 && go test ./internal/deskkit/ -run TestForgeGitlabCoverage -count=1` | pass exit=0 sandbox=container-netns | sha256:78d8e5150ae2 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 5f906464a && statusgen --consumers --root "$d" --brief forge-neutral/16 --base d97abb672~1; s=$?; rm -rf "$d"; exit $s` | pass exit=0 sandbox=container-netns | sha256:5af2c2ce7ae6 | 2026-12-22 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:b1d39c2c3e8cc299f645ddbed7d3cf253f3efa856a27c03557642f1181a8a428
Container-Image: sha256:2d801f5d075f0ba89ad9170ff48323845cb74c5599e3ef3d552751309404a458
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9497 run=74cf30f11635ceb214ae8c0b5ac7c306700785f0e14976e176b4a72b4ca89ad5 source=e1f7e539e2ba07307bdd49eafe25971d8fe28ea4 brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-6 tier=strong
Admission-Bracket: run=74cf30f11635ceb214ae8c0b5ac7c306700785f0e14976e176b4a72b4ca89ad5 source=e1f7e539e2ba07307bdd49eafe25971d8fe28ea4 tree=sha256:b1d39c2c3e8cc299f645ddbed7d3cf253f3efa856a27c03557642f1181a8a428 witness=sha256:8127b9adb325e21070ba795209da4ff22cee953e9e462de5b1c54a11dc55134e opened=2026-12-21T23:08:02Z closed=2026-12-22T00:19:38Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 13 | `grep -cE -e 'sender\.type' -e 'gh issue reopen' .github/workflows/verify-gate-close.yml` | pass exit=0 | sha256:f0b5c2c2211c | 2026-12-21 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e1f7e539e2ba |
| 15 | `grep -c 'self-withdraw' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go; grep -c 'verify-gate-refire' docs/streams/forge-gitlab/inventory.md tools/desk/cmd/deskclose/main.go` | pass exit=0 | sha256:edaa14e07dff | 2026-12-21 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=e1f7e539e2ba |
| 16 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -C tools/desk -v -count=1 -timeout 5m -run '^TestSelfWithdrawIDPinRejectsLoginOnlyMatch$' ./cmd/deskclose > "$o" && grep -F -- '--- PASS: TestSelfWithdrawIDPinRejectsLoginOnlyMatch ' "$o")` | pass exit=0 | sha256:fa8649658432 | 2026-12-21 | assay-verifier-app[bot] @ e1f7e539e2ba (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=2024206ebb5e red rc=1 · head=e1f7e539e2ba · delivering=5f906464ad7e output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
Verification-Attestation: medici-finance/assay#9497 run=74cf30f11635ceb214ae8c0b5ac7c306700785f0e14976e176b4a72b4ca89ad5 source=e1f7e539e2ba07307bdd49eafe25971d8fe28ea4 brief=docs/streams/forge-neutral/brief-16-deskclose-widened-lanes.md model=claude-opus-5-6 tier=strong

Ran by: non-implementer verifier on merged main

Admitted run 74cf30f11635 at Source e1f7e539e2ba07307bdd49eafe25971d8fe28ea4, statusgen and desk tools v1.0.106, darwin-arm64 host. deskdispatch --check-verifier exited 0 before the first row and again after this entry was written. deskpathguard rederive found 17 rows, 0 author-added, all from-base. The brief's Verify table is unchanged since the 2026-12-04 run. Commits since that run do touch the deskclose, deskkit trust and verify-gate-close sources, so every row was executed again here and nothing is carried over.

One attempt, run as a disjoint mixed assembly. The first table above is the closed container witness, the second is the host witness.
- Rows 13, 15 and 16 ran on the host with --rows 13,15,16 --fail-first --base 2024206ebb5e --delivering-commit 5f906464ad7e, from 23:06:56Z to 23:07:26Z on 2026-12-21. The delivering commit is the merge of medici-finance/assay#1172 and the base is its only parent.
- Rows 1-12, 14 and 17 ran in one container-netns admission bracket: verify-runner v1.0.106 by digest sha256:2d801f5d075f, docker --network none --read-only --cap-drop ALL, opened 2026-12-21T23:08:02Z, container run 2026-12-22T00:11:04Z to 00:19:11Z, closed 00:19:38Z. bracket-digest printed verdict=match, witness sha256:8127b9adb325.

Row results against Expect:
- Row 1 (check:ci): FAIL, exit 1, expected exit 0. The internal/deskkit package ended at 300.177s, the row's own 5m limit, with a goroutine dump taken while TestLowerIdentCostOnRandom was still running. The retained output is the last 20 lines, which hold no assertion failure and do not include the timeout banner. The container start waited about 50 minutes for a quieter host and began at a 1-minute load of about 28 with no other verifier container up; load then rose to 57 while row 1 ran. The row was not repeated for credit. This budget class is tracked on medici-finance/assay#8186.
- Row 2 (whole deskclose suite): pass, exit 0. This also covers the deskclose half of row 1.
- Rows 3-8 (self-withdraw, positive and negative paths): pass, exit 0.
- Rows 9-12 (verify-gate-refire, positive and negative paths): pass, exit 0.
- Row 13 (server-side guard grep): pass, exit 0. The delivering diff touches no workflow file.
- Row 14 (ReopenIssue on both backends, golden and coverage tests): pass, exit 0 on every chained command.
- Row 15 (both modes named in the usage text and the inventory): pass, exit 0.
- Row 16 (risk-bearing, check +mutation): pass at head, red at base 2024206ebb5e (rc=1), so the row discriminates.
- Row 17 (consumers routing claims): pass, exit 0.
16 of 17 rows pass, 1 fails.

Why the verdict is BLOCKED: the one non-pass row hit its time limit on an overloaded host, and no test assertion is known to have failed. Row 1 keeps its fail grade in the witness. It needs a fresh admitted run on a quiet host, or a reviewed change to the row's time limit; earlier entries measured internal/deskkit at 254s and 269s of the 300s limit on quieter hosts, so the margin is thin either way.

Supplemental runs, no acceptance credit, all in a scratch clone at the same Source:
- Row 1's two packages on the host with -timeout 30m: exit 0, 2449 top-level tests, none failed. cmd/deskclose took 4.5s and internal/deskkit 1092.7s, with the 1-minute load between 47 and 129.
- The same host run lists every test named in rows 3-12 and 14 as executed and passed, so those rows are not matching an empty test set (the lint notes that their selectors alone would not show this).
- Row 16 mutation: with the id comparison at lanes.go:239 disabled, the row 16 command exits 1 (lanes_test.go:234, want exit 5, got 0). Unmutated and restored trees both exit 0. The id half of the pin is a live control.
- Row 17 command: exit 0 with summary 4 corroborated, 0 disproved, 1 unchecked, as Expect states. The unchecked entry is the workflow file, a reviewer judgement by design.

Risk-bearing values (line numbers re-read at this Source):
- ENUMERATE: (1) self-withdraw id pin pr.Author.ID != self.id, tools/desk/cmd/deskclose/lanes.go:239; (2) unpinned-identity refusal ident.ID == 0, lanes.go:160; (3) roleVerifier = "verifier", lanes.go:48; (4) VerifyGateLabel = "verify-gate", tools/desk/internal/deskkit/trust.go:300; (5) the server-side closer guard, .github/workflows/verify-gate-close.yml:107, :135 and :142; (6) mode names, lanes.go:41-42; (7) becauseSuperseded and becauseAbandoned, lanes.go:52-53; (8) reasonNotPlanned = "not_planned", tools/desk/cmd/deskclose/verbs.go:41.
- RANK: 1 > 2 > 3 > 4 > 5 > 6 > 7 > 8. The pin and the unpinned refusal decide who may close an item. The role and label decide who may re-fire and on what. The rest are names.
- DERIVE:
RISK-VALUE: DERIVED — self-withdraw id pin = pr.Author.ID != self.id @ tools/desk/cmd/deskclose/lanes.go:239 — the brief requires login and numeric id together; row 16 is red at base and green at head, and the mutation above shows the comparison is live
RISK-VALUE: DERIVED — unpinned identity = 0 @ tools/desk/cmd/deskclose/lanes.go:160 — forgeidentity.go:53 defines 0 as unpinned, so refusing it stops a login-only match; row 7 covers it
RISK-VALUE: DERIVED — re-fire role = "verifier" @ tools/desk/cmd/deskclose/lanes.go:48 — equals the role that roletoken.go:45 maps verify-desk to; rows 9 and 10 cover both sides
RISK-VALUE: DERIVED — re-fire label = "verify-gate" @ tools/desk/internal/deskkit/trust.go:300 — equals the label condition at verify-gate-close.yml:67, so the server-side guard sees every item this lane may touch; row 11 covers the refusal

Repository lints from the home, for the desk's closure decision: statusgen --root . --lint exits 1 with 6 problems, on agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16, each saying --acceptance-forge is required. With --acceptance-forge it also exits 1 on the same six briefs, because this shell had no forge token and the human approvals could not be read. That leaves those six approvals unknown, not refused. Neither lint reports a problem on this brief.

Attempts:
- Attempt 1 started 2026-12-21T23:06:56Z, finished 2026-12-22T00:19:38Z, rows_run 17. Disposition: uncredited, reason credit-unchecked. bracket-digest --credit on the closed witness file printed verdict=match credit=could-not-check because that file is not inside a git work tree. The desk re-reads credit after landing.

**VERIFY: BLOCKED** row 1 exceeded its 5m package limit under host load (medici-finance/assay#8186); the other 16 of 17 rows pass at merged main e1f7e539e2ba, with row 16 red at base and green at head

## Review
Gate: **model** (from frontmatter — all four risk answers `no`; see gate-why for the reasoning that
each widened lane stays inside the identity/authority model `forge-neutral/13` already put a human
gate on, rather than opening a new one).

Core-system reviewer questions, answered in the verdict:
1. What single control stands between each widened lane and a close it should not perform? (Lane
   (a): the login-AND-id authorship pin. Lane (b): the role+label pin, backed by an INDEPENDENT
   server-side layer this brief cannot touch.) Is the single control alone acceptable? (For (a),
   yes — bounded by the App's own established authority over its own item, the write-scope of its
   own installation token, and the unchanged decision-label absolute refusal. For (b), the
   server-side guard is what makes "no" the right answer to whether the desk-level control alone
   would be acceptable — and it is present precisely because it is NOT.)
2. Does any Verify row prove a LOWER layer catches the fault with the UPPER layer bypassed? (Row
   13 reads `verify-gate-close.yml`'s own guard rather than trusting this brief's prose that it
   exists; rows 7/16 prove the id half of lane (a)'s pin is load-bearing by disabling it and
   watching the suite redden.)
3. Does lane (c) actually change anything, or only describe what already ships? (It changes
   nothing behavioral — confirm the `usage` const edit and any README addition make no claim
   `authority.go:254-276` does not already back.)
