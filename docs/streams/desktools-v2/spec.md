---
status: approved
---

# desktools-v2 — scoping document

**Status:** approved — ruled 2026-09-21 on #1319.
**Routes-to:** docs/streams/desktools-v2/

The stream was approved on 2026-09-21. The 2026-10-03 maintainer request in
[#2111](https://github.com/medici-finance/assay/issues/2111) extends it with the
Cobra/Viper CLI migration in §9. This is an additive migration within the same tool suite;
the existing forge/custody commitments and implementation sign-off gates remain.

**Amendment, 2026-10-08 (ruled on #2395, recorded in
[`DR-forge-neutral-36`](../decisions/DR-forge-neutral-36.md)):** library-first for offline and
frozen inputs only, in §2 Principle 2 and commitment 3. statusgen may link a narrow module's
offline and frozen packages; every online forge read stays on the read verb, `deskkit` stays
internal, and no credential moves into a process that has none today. The 2026-09-14 direction
in Principle 2 is amended in that part only; the rest of the approved text stands.

**Amendment, 2026-10-25 (ruled on #2395, recorded in
[`DR-forge-library`](../decisions/DR-forge-library.md), superseding `DR-forge-neutral-36`):**
one shared forge library for reads and writes, built by this stream. `deskread` and the write
verbs become thin command-line wrappers around it, statusgen links it for its forge calls, the
library owns the per-role-and-repository credential, gh/glab launches are held to at most 7 by a
down-only ratchet and git uses go-git. It amends §2 Principle 2, commitments 1 and 3 and §9's
module-boundary sentence; see the Principle 2 amendment of that date.

## 1. The problem — the forge abstraction leaks

The desk tools were written ad-hoc, one verb at a time, while the desk flows were still
changing week to week. That was the right call then: a tool built to a flow that is about to
change should not be over-architected. The flows have since solidified, and the ad-hoc
origin now shows as a recurring, single-shape bug: **GitHub-specific facts, and ambient
credentials, are reached PAST the forge seam, and each such reach generates its own defect.**

There already is a seam. `tools/desk/internal/deskkit/forge.go` declares one `Forge`
interface — the ~four-dozen operations a shipping desk tool consumes — and two complete
backends implement it: `forge_github.go` (seated on the official `go-gh` REST/GraphQL
client, handed an already-minted installation token, refusing an empty one) and
`forge_gitlab.go`. The interface is deliberately FROZEN at the operations a shipping tool
consumes, with token minting and budget/secret/rate wrapping held OUTSIDE it.

**The desk verbs are mostly on the seam already** (desk audit, 2026-09-16, `origin/main`):
`deskflip`, `deskreply`, `deskboard`, `deskpr`, `deskfile`, `deskpost` and `deskclose`'s
reads route through `forge_github.go`, and `forgeban` reddens the build on a new `gh`/`glab`
shell-out. What remains is not one bug but three shapes, each its own filed issue or audited
site:

| Issue / site | The reach-past-the-seam |
|---|---|
| #1145 | `cellctl gen_shims`' `HOME` override hides `gh`'s ambient credential from any shimmed verb that shells `gh`. |
| #1146 | `deskdispatch` attaches the token only to a child literally named `gh`, not to a script that itself shells `gh`. |
| #628 | an inherited `GH_TOKEN` forces ONE installation across every scan repo — the scanloop-in-container break. |
| #1019 | `deskclose` hardcodes the `pullRequest` GraphQL query shape and so cannot target an issue. |
| #1201 | `deskpushguard` hardcodes the remote name `"origin"`. |
| #884 | the push-transport guard does not expand `insteadOf` / `pushInsteadOf`, so a rewritten URL evades it. |
| **statusgen** | **the largest remaining `gh` dependency: a SEPARATE Go module shelling `gh` directly** — 26 `exec.Command("gh", …)` sites across 15 non-test files (re-counted 2026-09-17 on `origin/main`; among them `issues.go:577`, `autoflip.go:535,:615,:656,:666`, `autonomy.go:451,:479`, `scanissues.go:114`) — and NOT under the `forgeban` control at all. Its migration is **already owned and in progress elsewhere**: `forge-neutral/18` routes each read through the `deskread` verb (`statusgen/forgeread.go`). v2 does not redo that work; it brings `statusgen/**` under the ban so the zero `forge-neutral/18` reaches cannot regress (§2 Principle 2). |
| #305 / #834 / #838 | the forge-CLI shell-exec ban is a permit-register RATCHET (`tools/desk/internal/forgeban/allowlist.go`, `const allowedInvocationCeiling` — **now 5**, down from 24), not a closure-to-zero. |
| #1223 | the read path still shells `gh` where it could run a native installation-token client (the pilot; see §4). |

The common thread is one sentence: **a `Forge` exists, but reaching past it — with a
GitHub-specific fact, or with an ambient credential — is possible, so it keeps happening.**
v2's thesis is to make each such reach *structurally impossible*, not to fence them one at a
time. The three design principles in §2 are how.

## 2. Design principles (first-class — every brief inherits these)

### Principle 1 — CUSTODY is the foundation

Identity, not transport, is what v2 is really about. Three claims, stated so no brief has to
re-derive them:

- **(a) Explicit minted-token custody only — never an ambient CLI credential.** An action
  runs under the identity whose App key the *environment* holds. A verb is handed an
  explicitly-minted installation token and REFUSES an empty/unminted one; it never resolves
  whatever credential happens to be active (the `gh` keyring, an inherited `GH_TOKEN`). The
  App/PAT permission set is a ceiling; the minted-token handoff is the control.
- **(b) The re-minted credential in-environment is the App PRIVATE KEY (PEM) + installation
  id — not the short-lived token. So KEY PRESENCE IS THE CUSTODY BOUNDARY.** What an
  environment can *become* is decided by which minting key (PEM) it holds, because the
  short-lived token is derived on demand from that key. Custody is therefore a property of
  key provisioning, not of token handling: an environment with no role's PEM can mint
  nothing, whatever tokens drift through it.
- **(c) The safety property is "each environment holds exactly one role's minting key and
  nothing else."** This is a provisioning discipline. The desk containers approximate it
  already. The **desktop is the MOST confused environment, not a benign one**: it holds a
  human's ambient CLI token *plus* possibly several role PEMs at once, so ambient-fallback
  there silently runs as whoever was last active. The goal is to make the desktop **behave
  like a locked container** — explicit-only, no ambient fallback — so the same custody
  invariant holds whether a verb runs in a container or on the desktop.

The two credential-custody briefs cite this framing: `desktools-v2/03` (the native read
client's custody contract) and `desktools-v2/06` (installation-token scoping); the statusgen
custody proof in `desktools-v2/08` inherits it too.

### Principle 2 — the READ PATH covers statusgen, across the `deskread` verb boundary

"Retire `gh` in the read path" (#1223) is NOT done when the desk verbs are done. statusgen
shells `gh` directly across its scan, auto-flip, autonomy and corroboration reads (§1 table).
It is the `scanloop`-blind root (#628): `scanloop` invokes `statusgen --scan-issues`, which
shells `gh`, so a container with no ambient `gh` credential reads an empty queue and goes
blind.

**How statusgen reaches the seam is already decided, and v2 adopts that decision rather than
reopening it.** statusgen is its own Go module and does not import `deskkit`; the header of
`statusgen/forgeread.go` records that this "is deliberate and it stays: the seam is reached by
RUNNING the desk-tools read verb (`deskread`) and parsing its JSON, not by linking a package."
That is the driver's direction of 2026-09-14 as recorded in `forge-neutral/18` ("desk-tools
owns the seam"), and it is landed code, not a proposal: `tools/desk/cmd/deskread/` exists,
`forgeReader` defaults to an offline three-state reader, and the first statusgen read has
already moved onto it. `deskread` authenticates as the session's minted App role through the
`deskkit` resolver and has no ambient-credential fallback, so a read that moves onto it
inherits Principle 1's custody posture with no work in statusgen itself.

An earlier draft of this document proposed the opposite — promote `deskkit` to an importable
shared library and have statusgen link it. **That proposal is withdrawn.** It contradicted a
recorded direction and the tree, and it duplicated `forge-neutral/18`, which owns the
statusgen migration end to end (its completion test is zero forge-CLI sites in `statusgen/`).
The two briefs that carried it are gone: `desktools-v2/07` is withdrawn (its number is not
reused) and `desktools-v2/08` is re-scoped to the part no other brief owns.

What v2 contributes to the statusgen read path is therefore enforcement and proof, not
migration:

- **The ban covers `statusgen/**`** (`desktools-v2/02`). statusgen has never had a permit row
  because `forgeban` counts desk-tools call sites only; the v2 counter includes it, so
  `forge-neutral/18`'s progress is visible as a falling count.
- **The zero is held** (`desktools-v2/08`). Once `forge-neutral/18` reaches zero, the
  statusgen half of the counter flips from advisory to failing, and a container-shaped proof
  — no `gh` on `PATH`, no ambient credential, only the role's minting key — shows the scan
  reads a real queue or reports could-not-check, never an empty one. `forge-neutral/18` is
  `gate: model` with every risk answer `no` and does not carry that proof.

#### Amendment, 2026-10-08 — library-first for offline and frozen inputs only (`DR-forge-neutral-36`)

`docs/library-first.md` sets out library-first reuse across modules. The driver ruled on #2395
for option 1, recorded in [`DR-forge-neutral-36`](../decisions/DR-forge-neutral-36.md):
library-first for offline and frozen inputs only. statusgen may link a narrow module's offline
and frozen packages. Every online forge read stays on the `deskread` verb, `deskkit` stays
internal, and no credential moves into a process that has none today. The 2026-09-14 direction
above is amended in that part only; the rest of it stands. This is narrower than the withdrawn
proposal: nothing here makes `deskkit` importable.

- `forge-neutral/36` (human-gated) extracts a narrow `forgeread` module with the OpenIssues
  slice. statusgen may link only its offline and frozen packages, never an authenticated read
  adapter. `deskread` composes the credential and calls the adapters. The ruling makes /36
  eligible for pick-up; it is not /36's sign-off, and /36 keeps its own human gate.
- Retiring the `deskread` bridge for any online read is outside the ruling. It would need its
  own human-gated brief and a driver ruling, and none is authored.
- A CI read keeps `forge-neutral/34`'s explicit admission.

One correction is independent of the ruling: `desktools-v2/08`'s final zero follows both
`forge-neutral/18` and `/35`, because /18 deliberately leaves the control-feeding reads to /35.

#### Amendment, 2026-10-25 — one shared forge library for reads and writes (`DR-forge-library`)

The driver's ruling on #2395, recorded in [`DR-forge-library`](../decisions/DR-forge-library.md),
supersedes the 2026-10-08 amendment above (kept as history):

- **One library, thin wrappers.** This stream builds one shared forge library for reads and
  writes (`desktools-v2/75`). `deskread` and the write verbs (`deskpost`, `deskpr`, `deskreply`,
  `deskfile`, `deskevidence`, `deskrun` and the rest) become thin command-line wrappers around
  it. Callers see enumerated typed operations, never raw URLs, requests or queries
  (Principle 3 unchanged).
- **statusgen links it.** statusgen's forge calls go through the library instead of running a
  desk-tools command (`desktools-v2/77`). The verb boundary of 2026-09-14 is retired for
  statusgen's forge access; `deskkit` itself stays internal, which is why the library is placed
  outside `tools/desk/internal/` (proposed root module `forgeclient/`, decided at /75's gate).
- **The library owns the credential.** One client per role and repository, the token in a
  private field no caller can read, never an ambient fallback. DR-desktools-v2-03,
  DR-forge-neutral-34, DR-forge-neutral-14, DR-forge-neutral-17 and DR-forge-gitlab-11 move into
  it unchanged. Custody-first (Principle 1) now binds at the library's constructor.
- **Launch ratchets.** gh/glab: at most 7 launch sites across desk-tools and statusgen, down-only
  (`desktools-v2/75` adds the ratchet at its pickup count; `desktools-v2/77` lowers it to the
  clean count, at most 7, and asserts it once statusgen's gh launches count 0). git: go-git, a git launch only where go-git cannot do the operation, on
  its own down-only ratchet (`desktools-v2/76`).
- `forge-neutral/18` and `/35` still move statusgen's reads onto its injected reader seam; the
  seam's transport changes under /77. `desktools-v2/08` still holds statusgen's gh count (the
  counter's class a) at zero. statusgen's other counted forge facts are not /08's: the GraphQL
  blocks (class c) retire with forge-neutral/18's reads, and the `origin`-based forge
  classification (class b) and API host literals (class d) with /77, whose row 9 asserts the
  whole `statusgen sites:` total at `0`. Its Task 7 then widens /08's class a gate to that whole
  total, so a site re-added later fails CI (row 11). /77 depends on /08 (wave 8), so the class a
  gate and the `statusgen/**` path entry always land first and /08 never narrows /77's gate.

### Principle 3 — PURPOSE-BUILT QUERIES (typed access-pattern operations)

The v2 Forge library exposes typed **access-pattern** operations — e.g. *review-queue
snapshot*, *head-sha for these PRs*, *board sweep read* — each backend implementing the
operation with ONE tuned query (a GitHub GraphQL document, a GitLab equivalent) rather than a
generic per-item call. Three reasons, each a class of pain v2 attacks:

- **(a) N+1 → one round-trip** — latency: a board sweep that made one call per PR makes one.
- **(b) Fewer calls = rate-limit headroom** — this attacks the recurring
  secondary-rate-limit blindness class (a desk that trips the secondary limit reads empty and
  cannot tell empty from blind).
- **(c) One GraphQL read is a single CONSISTENT snapshot** — which directly serves the
  fresh-views / freshness property: N sequential REST calls can straddle a main-advance and
  *tear* (half the reads see the old head, half the new), where one snapshot cannot.

Two cautions baked into the brief, not left to the implementer:

- **GitHub GraphQL has a query-cost / point budget.** Access-pattern queries are tuned to
  MINIMAL cost, not maximal fetch, and each is MEASURED — calls and points before/after, one
  variable at a time.
- **Raw queries never cross the `Forge` interface.** Callers see typed operations and typed
  results; the GraphQL document lives inside the backend, so a GitHub-specific query cannot
  leak past the seam (the same rule Principle-2 enforcement — the ban-lint — checks).

This layer is `desktools-v2/09`.

## 3. What v2 is (and is not)

**v2 is the enforcement-and-native-client layer that makes reaching past the seam impossible,
holds statusgen at zero once its sibling migration lands, migrates the unrouted leak sites,
exposes purpose-built access-pattern queries, and puts one outbound-write check at the write
seam (§8), and standardizes maintained command-line tools on Cobra and Viper (§9).** It is not a second fork of the tools
and not a rewrite of the two backends — both are complete and stay.

Architectural commitments (including the additive CLI contract of §9):

1. **ONE seam, and only the two backends may speak GitHub/GitLab.** Every transport, identity
   handoff, query construction, remote name, and subprocess name passes through
   `deskkit.Forge`. (Principle 3's "no raw query crosses the interface" is the query half of
   this.) *(2026-10-25, `DR-forge-library`: the seam becomes the shared forge library that
   `desktools-v2/75` builds; the backends move behind it and the rule is otherwise unchanged.)*
2. **A ban-lint that makes the reach-past a red build, not a code-review catch** — and that
   covers statusgen, which is not under `forgeban` today.
3. **The cross-module boundary is a VERB, not a package.** A second module reaches the seam
   by running `deskread` and parsing its versioned envelope (Principle 2); `deskkit` stays
   internal. v2 enforces that boundary, it does not replace it. (The 2026-10-08 amendment in
   Principle 2, `DR-forge-neutral-36`, let statusgen link a narrow module's offline and frozen
   packages. *Superseded 2026-10-25 by `DR-forge-library`: the cross-module boundary is the
   shared forge library, a narrow typed package with its own credential, which statusgen
   links; `deskkit` stays internal.*)
4. **Custody-first native clients** (Principle 1): explicit minted-token, key-presence
   boundary, refuse-ambient — on the desk read path and on statusgen.
5. **Incremental, tool-by-tool migration, with the old path REMOVED as each lands.**
6. **One outbound-write check, at the one place every write already passes** (§8): what a
   deployment may write to a forge is enforced by the tools, keyed on the target's visibility,
   not remembered per verb or carried as prose in a skill.

7. **Cobra command trees and Viper configuration for every maintained CLI** (§9), with
   generated help and explicit configuration bindings. Existing domain gates and forge
   seams remain below the command adapter; library adoption must not change authority.

## 4. Boundary with the sibling streams — no duplication

- **`forge-neutral`** (active) — makes the desk verbs the only sanctioned forge *write* path
  on GitHub *and* GitLab, adds the resolver/custody that decides *which* forge and *which*
  identity performs a write (`forge-neutral/01`), **and owns statusgen's forge path as well**:
  `forge-neutral/07` (acting identity, implemented), `forge-neutral/08` (forge-aware reads,
  implemented) and `forge-neutral/18` (statusgen off `gh` through the `deskread` verb,
  in progress). **v2 depends on its resolver and on `forge-neutral/18`'s migration and
  re-implements neither.** An earlier draft of this section said forge-neutral owned only the
  write path and that no v2 brief duplicated a sibling brief; both statements were wrong —
  the draft's statusgen-migration brief duplicated `forge-neutral/18` under an incompatible
  design. The overlap is resolved in forge-neutral's favour: it keeps the migration, and v2's
  statusgen work shrinks to the ban coverage and the held zero (`desktools-v2/02`, `/08`).
  v2's own contribution is the *ban* (extended to statusgen), the *custody contract* on the
  native read client, the *access-pattern query layer*, and the *outbound-write check*.
- **`desktools-go-git`** (active) — moves the desk tools' *git* operations off the `git`
  binary onto `go-git`. The push-guard remote-name / `insteadOf` gaps (#1201, #884) sit at the
  edge of its territory; v2 owns them from the *forge-assumption* angle and coordinates the
  transport half.
- **`desk-tools`** (active) — the general planning board for the current `tools/desk/` suite.
  v2 is the *architectural* successor for the forge-abstraction slice specifically.

**Litmus for "belongs to v2":** the work makes reaching past the `Forge` seam impossible (the
ban-lint, including its `statusgen/**` coverage), codifies custody on a desk-side native read,
migrates a named forge-assumption leak site, adds a purpose-built access-pattern query, or
belongs to the single outbound-write check. Migrating a statusgen read is `forge-neutral/18`'s. Write-path verb migration is forge-neutral's; git-transport
migration is desktools-go-git's.

## 5. The pilot and the reframed centre of gravity

#1223 ("retire `gh` shell-out in the read path for a native installation-token client") is the
first concrete migration. The desk audit (2026-09-16) reframed where the weight is: the desk
verbs are ~mostly migrated, with five sanctioned `gh` exceptions that are token-custody
decisions rather than transport gaps (`deskadvisory/advisory.go:183` `gh auth token`,
`deskdigest/exec.go:47`, `deskmerge/exec.go:114` write-only, `deskdisposition/exec.go:30`,
`deskpushguard/main.go:409`). The **higher-value read-path target is statusgen** (Principle 2),
and that migration is `forge-neutral/18`'s, through `deskread`. #1223's read-path fix is only
real once it reaches statusgen and unblocks `scanloop`; v2's part in that is to make the
result measurable (`02`) and irreversible (`08`), not to perform it a second time.

## 6. Definition of done for the stream

The stream is done when: the ban-lint is wired and **failing** (not advisory) with a count of
zero reach-past sites outside the two backends, **and it covers statusgen**; **statusgen's
forge reads run through `deskread` under explicit minted-token custody, not `gh`, and that
zero is a failing check**; every issue in §1's table is closed by a landed migration whose old path was
removed in the same change; the custody invariant (Principle 1) holds on the desktop as in a
container; the access-pattern query layer serves at least the board/review-queue sweep as
one measured, single-snapshot round-trip; and every outward write passes the one outbound
check of §8, with the ban-lint proving no write path is constructed around it. The CLI
migration is also complete: every maintained entrypoint in the source-derived inventory
uses Cobra/Viper or has a delivered retirement, no tool is unowned, and the behavior and
coverage gate runs in the actual PR CI path (§9, desktools-v2/17).

## 7. Open questions for the approver

1. **Scope of the ban-lint's third pattern** — start narrow (subprocess `gh`, remote
   `"origin"`, `pullRequest`/`mergeRequest` GraphQL blocks) and widen by evidence, or specify
   the full pattern up front?
2. **Which stream holds the statusgen zero** — this document assigns the post-migration
   enforcement (`desktools-v2/08`) to v2 because the counter is v2's. The alternative is to
   fold that brief into `forge-neutral` behind `forge-neutral/18`. Either is coherent; what
   must not recur is two streams each owning the migration.
3. **Native-client boundary with forge-neutral** — v2's native read clients consume a minted
   token; minting stays in the identity layer (forge-neutral). Confirm this split.
4. **desktools-go-git handoff for #1201/#884** — v2 owns the forge-assumption half; confirm.
5. **Outbound-check overrides (§8)** — whether a withheld-identifier or house-callout refusal
   on a public target may be overridden from the verb at all. `desktools-v2/10` proposes not,
   and puts the question to the human gate.

## 8. Outbound writes — one check at the write seam

The driver's direction of 2026-09-17: a deployment's rules about what may be written to a
forge should be enforced at a lower layer, in a discrete format, by the desk tools — not by
skill prose an agent has to remember.

### 8.1 What happened (one deployment, one day, stated without its identifiers)

1. **An issue filed on a public repository named identifiers that deployment withholds.** It
   was filed through `deskfile new`, which passed every check it runs.
2. **A pull request's diff carried a withheld repository name in a comment in a test file.**
   Nothing on the push path looked for it; it passed review and was caught only by a
   merge-gate sweep afterwards, which costs a review round trip per attempt because that gate
   deliberately does not say what it matched.
3. **The body scan that protects PR bodies is not applied uniformly.** The table below is the
   evidence. Incident 1 is its first row; incident 2 is its `deskpr create/update` diff cell.

All three are the same defect: each check is called by each verb that remembered to call it.

### 8.2 Which outward verb runs which check today

Established from `tools/desk/cmd/*` on `origin/main`, 2026-09-17. **Secret** is the credential
and entropy scan (`deskkit.ScanSurface` / `BodyCheck`, `bodycheck.go:313,329`).
**Self-contained** is the public-target scan (`deskkit.SelfContainCheck`, `selfcontain.go:218`),
which also carries the **withheld-identifier** category (`WithheldIdentifiers`,
`selfcontain.go:160`) — there is no separate withheld call, so a verb without the one has
neither. It applies only when the target is not known-private (`SelfContainApplies`,
`selfcontain.go:200`). **Override** is the audited `--force-scan-override "<reason>"` path
(`HandleScanRefusal`, `scanoverride.go`). No verb runs a personal-data check of any kind.

| Verb (write) | Surface | Secret | Self-contained + withheld (public targets) | Override offered |
|---|---|---|---|---|
| `deskfile new` (`FileIssue`, `deskfile.go:661`) | issue title + body | yes (`deskfile.go:545,548`) | **no** | no ("No override flag exists", `deskfile.go:540`) |
| `deskfile attach` (`PostCommentTyped`, `:812`) | comment body | yes (`:780`) | **no** | no |
| `deskpr create` (`CreateDraftChange`, `deskpr.go:335`) | PR title + body | yes (`deskpr.go:178,720`) | yes (`deskpr.go:232`) | yes |
| `deskpr create` / `update` (the push) | branch name | yes (`deskpr.go:724`) | **no** | yes |
| `deskpr create` / `update` (the push) | branch diff | secret arms + ruling-claim guard only (`deskpr.go:762,766`) | **no** | yes |
| `deskpr create` / `update` (the push) | commit messages | **no** | **no** | — |
| `deskpr edit` (`EditChange`, `edit.go:273`) | PR title + body | yes (`edit.go:98,105`) | yes (`edit.go:221`) | yes |
| `deskreply` reply and `--workpad` (`deskreply.go:321`, `workpad.go:100,243`) | reply body | yes (`deskreply.go:162`) | yes (`deskreply.go:172`) | yes |
| `deskpost comment` (`comment.go:186,189`) | comment body | yes (`comment.go:54`) | yes (`comment.go:64`) | no |
| `deskpost review` (`forgeclient.go:303`) | review body | yes (`review.go:128`) | yes (`review.go:136`) | no |
| `deskevidence` (`WriteFile`, `deskevidence.go:370,422`) | file content (added lines) | yes (`deskevidence.go:281`) | **no** | no |
| `deskevidence` (`CreateDraftChange`, `:442`) | tool-composed PR title + body | **no** | **no** | — |
| `deskclose` (`PostCommentTyped`, `github.go:189`) | tool-composed pre-close comment, which can name a cross-repository canonical target | **no** | **no** | — |
| `deskprovenance` (`main.go:238,241`) | tool-composed comment | **no** | **no** | — |
| `desklabel`, `deskpost label`, `deskflip`, `deskdispatch`, `deskfile new`, `deskclose superseded` (`ApplyLabels`) | label names | **no** | **no** | — |
| `deskpushguard` (pre-push hook) | commit messages, ref names, diff | **no** — it guards lineage and merged-branch pushes, and scans no text | **no** | — |

Read by target visibility: on a **private** target every row's self-containment cell is
inert by design, so the columns differ only on a **public or unknown** target — which is
exactly where the gaps are. Five of sixteen rows run it; issue filing, issue comments,
file writes, every tool-composed body, labels, and everything that leaves by `git push`
do not. The override is just as uneven: `deskpr` and `deskreply` offer it, while `deskfile`,
`deskpost` and `deskevidence` scan and refuse with no audited way through — the shape that
has pushed workers off the sanctioned transport before (`scanoverride.go` header).

### 8.3 The design

**One function, called in one place.** Every `Forge` a desk tool holds is constructed at a
single site — `ResolveForge` (`forgeresolve.go:451`), a property already pinned by
`TestForgeSingleConstructionSite` (`forgeresolve_test.go:282`). The backend it returns is
wrapped there by a checking decorator whose text-carrying write methods (`FileIssue`,
`PostComment`, `PostCommentTyped`, `EditComment`, `CreateDraftChange`, `EditChange`,
`PostReview`, `ApplyLabels`, `WriteFile`) call one function, `OutboundCheck`, before
delegating. A new verb cannot forget the check because it never holds an unchecked `Forge`.
This keeps `forge.go`'s own rule — body checks WRAP the interface and live in neither
backend — and moves the wrap from "each tool, around each call" to "once, where the `Forge`
is made". Text that leaves by `git push` instead of a `Forge` call (added diff lines, commit
messages in the pushed range, ref names) reaches the same function from the two places a push
is already inspected: `deskpr`'s pre-push scan and the `deskpushguard` hook.

**Keyed on the target's visibility.** The allowed-repos roster already states it per
repository — `ASSAY_ALLOWED_REPOS` entries are `owner/name[:ci|:no-ci][:public|:private|:internal]`
(`rosterconfig.go:86-91`; the `Visibility` type, `config.go:34-75`), read by `RepoVisibility` (`config.go:174`) with
no network call, and `VisibilityRiskClassed` (`config.go:197`) already fails closed:
everything except a known-private repository is treated as public.

| Layer (compiled, generic, ships with the tools) | Targets |
|---|---|
| secret / entropy scan | all |
| personal-data pass — e-mail addresses and phone-number shapes, with an allow-list for forge no-reply addresses and reserved example domains | all |
| self-containment — references that only resolve inside a private deployment | public and unknown |
| withheld identifiers — the deployment's configured set | public and unknown |

**It refuses; it never rewrites.** A refusal names the rule id, the surface and the line. The
author's text is never edited, redacted or "fixed" by the tool: a silent rewrite changes what
an author said under their identity, and a redaction that misses by one character still
publishes. Overrides reuse the existing audited `--force-scan-override "<reason>"` shape,
offered uniformly by every verb instead of by two of them (`desktools-v2/10`).

**Deployment-specific vocabulary is never compiled in.** `selfcontain.go` already holds that
line for the withheld set. A deployment whose rules need more than a list of identifiers — its
own token map, its own sweep — supplies an executable, on the callout plumbing three gates
already share (`tools/desk/internal/deskkit/callout.go`, `tools/desk/internal/deskkit/riskcallout.go`,
`tools/desk/internal/deskkit/untrustscan.go:432`, `tools/desk/cmd/writeguard/callout.go`): an absolute-path executable that is not group- or
world-writable, one JSON object on stdin, fail-closed on every way the question can go
unanswered, and ONLY-WIDENS — compiled checks answer first and a callout can add a block but
never clear one. The three differ in their ANSWER format (`allow` / `block <reason>` for the
write guard; a JSON object for the risk classifier and the inbound scan); the outbound callout
takes the write guard's, since its question is the same yes/no (`desktools-v2/11`).

**What the forge never sees.** A refusal is local: stderr may name the rule, the line and the
span so the author can act. Nothing about a match — not the span, not a callout's reason
text — is written to the forge, and the audit log records the rule id and a digest of the
content, never the content.

## 9. Standard command parsing, configuration and help — 2026-10-03

Requested in [#2111](https://github.com/medici-finance/assay/issues/2111): use **Cobra**
for command/subcommand trees, argument and flag parsing, and generated help; use **Viper**
for explicitly declared configuration bindings and resolution. This applies to **all
maintained command-line tools**, including cellctl, every desk binary, statusgen, qualgen,
module-local maintenance/lint/generation tools and operator-facing launch scripts. Internal
test fixtures and demos are distinguished by evidence, not silently counted as migrated.
An operator script must either become a transparent adapter to a migrated Go command or
have a bounded Go-port owner. A small tool is not an exception.

### Command contract

- Root and nested `--help`/`-h`, Cobra `help <command>` and release version output work
  offline before required execution arguments, config/cell discovery, roster echo,
  credential reads/mints, guards with effects, locks/worktrees, network or child execution.
  Help must not require a valid cell or role. Actual execution retains every admission check.
- Help/reference content is generated from the command definitions. One command tree owns
  the flags, defaults and documentation; imported libraries wrapped around old parsing/help
  do not satisfy the requirement.
- Preserve deployed command names, documented aliases, existing flag/positional spellings,
  machine stdout/stderr, exit codes and wrappers. Record deliberate corrections separately:
  conventional help and flag handling may improve without silently changing an operational
  result. The contract explicitly covers `--flag=value`, `--flag value`, `--`, repeated flags,
  dash-leading values, required arguments, unknown flags and persistent flags.
- No new runtime policy engine or mandatory config file is introduced. Each independent
  module keeps its boundary; statusgen never imports internal deskkit for CLI reuse. (Its forge
  access moves from `deskread` to the shared forge library under `desktools-v2/77`,
  `DR-forge-library`; the CLI migration does not depend on that.) Unrequested completion commands are disabled by default.

### Configuration contract

- Construct a fresh Viper instance per invocation and bind explicit allowed keys to Cobra
  flags, permitted environment names, the existing config inputs and defaults. Typed options
  must be obtained from those resolved values and demonstrably reach the handler. Tools with
  flags/defaults only use those bindings; they do not gain invented config files or settings.
- Preserve the existing **per-key** precedence and explicit-empty/unset semantics. Before
  changing a parser, capture its actual resolution matrix. Viper's generic precedence is not
  a ruling to let environment variables override a file whose authority was file-only.
- Retain roster, identity, custody and policy validation in their existing owners. Do not
  enable blanket AutomaticEnv, automatic home/current-directory config discovery, remote
  config, credential values on argv or global mutable Viper state. Help and diagnostics
  expose neither secret values nor resolved roster contents.
- A compatibility decoder may read an existing data format, such as cell.env, without
  executing it. It must not become a second configuration resolver. Persisted config changes
  need documented round-trip/atomic behavior and explicit compatibility evidence.

### Rollout and acceptance

**Amendment, 2026-10-18.** Ratification of the target architecture at revision 23f655f5d: https://github.com/medici-finance/assay/issues/2500#issuecomment-6137853872
The new-tool rule has no ruling of its own: it applies that ratification and the request in medici-finance/assay#2111.
Under the target architecture, Cobra/Viper is a
requirement for every **new** command and verb adapter and for every surviving CLI, not a
port of every existing verb: ports of verbs whose domain retires are withdrawn and their
entrypoints are `exempt` until retired. Normative text: [cli-contract.md §7](cli-contract.md#7-new-tools-and-retiring-tools--2026-10-18).
The paragraphs below stand for the surviving tools.

`desktools-v2/15` supplies the foundation, a source-derived complete inventory, and **authors
bounded implementation briefs for every remaining tool in that same deliverable**. Each row
names its existing implementation owner; no unassigned bucket or promise to plan later is
acceptable. Keep a child at most five simple binaries or one complex CLI, all <= L.
`desktools-v2/16` migrates cellctl as the reference implementation. Those newly authored
children depend on the reference; `desktools-v2/17` must depend on all of them and may not
complete with pending rows. The current /17 edge to /16 is extended by /15 before the
foundation is complete, with inverse edges and waves recalculated together.

The existing unfinished briefs /06, /08, /11 and /12 inherit this contract without taking
ownership of a second CLI migration. They retain their original custody, forge-ban,
callout and platform deliverables; the inventory routes their CLI consumers explicitly.
In particular, /12 has compatibility guidance only and does not consume /15. All new CLI
platform fixtures and executable checks belong to /15, /16, the migration children and
/17; they cover both Windows/POSIX semantics regardless of whether /12 has landed.
Completed/implemented briefs and their Evidence are not rewritten as if they already used
Cobra/Viper. The regression floor of /14 remains binding; only explicit help differences
are removed from obsolete shell-help comparisons, never unrelated behavior checks.

Acceptance exercises actual binaries and config-to-handler flow, including missing and
malformed configuration on help, per-platform source semantics, stable non-help outputs,
independent domain admission and multiple invocations in one process. Negative controls
must fail on an omitted tool, ignored Viper binding, effectful help, reintroduced custom
parser or widened configuration source. A staged CI patch is not a live completion gate.

## 10. Attributed performance — requested amendment, 19 October 2026

The [perf-v3 contract](../../performance-attribution-spec.md) extends the future tool suite
with qualified local brief/issue attribution, logical session and unique agent/invocation IDs,
originating desk role and actual assigned role. Desks/launchers set explicit environment
context; real CLI adapters accept validated overrides. Each subprocess records its own work
and carries causal links. Measure actual forge attempts, request duration and attributable
GraphQL points, preserving unknown/estimated coverage and preventing parent/child duplication.

This is new versioned local workflow disclosure with an explicit additional profile. Preserve
perf-v1/perf-v2, their defaults and tests; no existing opt-in authorizes new work linkage or
remote transmission. perfrec stays the credential-free library and one local writer; future
perfdata import owns aliased collection/export, storage and transport. No database/API is a
prerequisite for local v3. Required audit, quota enforcement and custody are unaffected.

Deliver through new /63 (schema/resolver/readers), /64 (launch and CLI/env context), /65
(provider timing/cost), then unfinished /62 and statusgen/26. CLI migrations/new tools adopt
this shared seam through cli-contract.md rather than duplicating parsers or stopping at v2
collection. Preserve completed /61's implementation/Evidence; collection's admission state is unchanged. The
new implementation briefs carry their own disclosure gates; this authoring revision does
not claim those gates passed or activate deployment.

### Query/cache service observations

The [same v3 contract](../../performance-attribution-spec.md#querycache-service-and-passthrough-boundaries)
also covers service/client latency and per-handler cache/coalescing work, separately from
actual provider sends, timing and cost. Shared refreshes count actual pages once; direct,
service-passthrough, refresh, poll and repair origins remain visible. /63 freezes bounded
kinds/reducer fixtures; /65 supplies provider observations and existing forge-neutral/37–45
owns service implementation/qualification. Local v3 requires no unshipped service or database.
No implicit diagnostic propagation, raw work locator forwarding or per-handler process-CPU
attribution is permitted; missing service coverage is unknown.

## 11. Shared write-policy extraction — 18 October 2026

[Write policy](../../write-policy.md) is a proposed additive extraction into the
existing deskcore module. /66 owns the evaluator, writeguard adapter and actual-consumer
census; writeguard keeps its current CLI parser (the /31 port is withdrawn).
Other guards keep their semantic owners. Managed consumers require allocation-bound
inputs and separate sandbox/packaging qualification. Before pickup apply brief-v1
§4.1.1 and current engineering guidelines; this amendment does not activate a hook.

Target-consumer clarification, 19 October 2026: graph-execution/22 directly consumes
/66 for the local harness boundary and independent sandbox proof. desktools-v2/31's
parser port is withdrawn (medici-finance/assay#3409 merged, ruled at
medici-finance/assay#3420), so /66 has no parser-port edge: writeguard keeps its current
parser, routed exempt, and /66 owns the hook adapter. The guard controls are not retired.

## Candidate-plus-priority integration — requested 23 October 2026

Reuse [the efficiency contract](../../desk-workflow-efficiency-spec.md#21-candidate-plus-priority-planner--requested-amendment-23-october-2026)
and its [owner reconciliation](../../desk-workflow-efficiency-change-map.md#candidate-plus-priority-ownership-reconciliation--23-october-2026).
v2 supplies admitted typed access-pattern reads and custody, not a second queue policy or
scheduler. /09's completed ReviewQueueSnapshot is reused unchanged until a measured missing
input warrants a bounded backend extension. /20–21 coordinate CLI compatibility with
existing desk-tools/39–43; parser work must not recreate classification or priority joins.

Prose and discrete clients pass the same qualified observations to the existing pure role
planner with explicit policy/time/capacity. Provider query count, points, pages and retained
freshness are measured under the ranked model; claims/effects stay with their role executor.
The public direct-reader bridge remains independent of R6. Do not modify completed /09
Evidence, add an authenticated read to an offline library or revive withdrawn core plans.
