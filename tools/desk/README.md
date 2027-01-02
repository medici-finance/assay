# tools/desk — desk-tools binaries

Purpose-built, policy-in-code Go tools that make the methodology's standing loops
(review-desk, verify-desk, worker-desk, next-job) zero-prompt for **workflow
verbs** while keeping per-brief payload gating intact. The scoping and threat
model — constraints **C-1…C-10**, binding here — are maintained in the desk-tools
operator notes, kept outside this published tree.

Layout mirrors the root [`statusgen/`](../../statusgen/README.md) tree: this directory is its own Go module
(`github.com/medici-finance/assay/tools/desk`) wired into the repo `go.work`.

```
tools/desk/
  go.mod
  internal/deskkit/   ← shared safety plumbing (brief 01)
  cmd/<tool>/         ← one binary per workflow verb (deskpr = brief 04; 02/03/05/07 pending)
  dist/               ← desk-build output (unprivileged, git-ignored)
                        (MANIFEST.sha256 is written into the INSTALL dir, never here; see Build & install)
```

**New here?** The table below is the whole surface, one line per binary; then
[Your first hour with desk-tools](#your-first-hour-with-desk-tools) is the how-to.
Everything after that is the deep reference, one section per tool, and you do not need
it on day one.

## Review observation library contract

The desk module's `internal/reviewflow` package provides a pure, typed
[review-observation-v1](../../spec/review-observation-v1.md) boundary. It binds the
full admitted population to provider/host/repository identity, exact revisions,
independent lane facts, coverage and explicit freshness policy. Derived row totals
are uncapped; incomplete reads cannot become an idle success. Observations and
proposed verbs are advisory and do not grant claims or permission to write.

`deskboard` shares classifier input assembly and `reviewloop plan` shares plan
assembly with this API. Their existing flags and output remain compatible. The
collector is `deskboard review-queue --out FILE`; `reviewloop plan --snapshot`
selects locally. `deskdispatch --kit review --pr N --observation FILE` validates
an advisory source handoff and shares one preparation context with its packet.
The [operator contract](../../docs/deskboard.md) records freshness boundaries,
exact-source reuse, measured costs and separate live adoption. The legacy idle
cadence is unchanged; library planners require explicit policy, clock and cutoff.

## Review planner state contract

`reviewloop plan` proposes review dispatches and draft-to-ready operations from the
supplied board; it does not execute either operation. A posted review verdict is
not evidence that a reviewer is currently assigned, and verdict kinds and outcomes
must remain distinct. The audit ledger records completed writes; planning must not
reparse its complete history separately for each proposed operation.

Planning uses only the supplied board observations and performs zero audit-history
loads ([issue #2793](https://github.com/medici-finance/assay/issues/2793)). Historical
review verdicts, including legacy generic `review` entries, cannot suppress a new
review dispatch. Historical `ready` entries cannot suppress a current `FLIP`: a
still-draft PR needs the retry that `deskpost ready` already permits (#805).

Coalescing suppresses repeated keys within a plan and operations whose head is
unresolved. It does not reserve a reviewer or authorize a write. Before execution,
`deskdispatch` must acquire a live reviewer claim; `deskpost` must validate history
under its outward lock and recheck current forge state and exact write identity.
Missing, unreadable or corrupt audit history does not change a plan, and still
retains its existing meaning at those write boundaries. No retained history is
changed or discarded.

## Tool reference

| Tool | Verb(s) | Class | Write budget + breaker |
|------|---------|-------|------------------------|
| `deskboard` | `change`, `review-queue`, `prs`, `actions`, `reviews`, `queue`, `health`, `awaiting` (alias `nextup`), `dispatch` (aliases `todo`, `next`, `next-up`), `throughput`, `scope`, `policydrift`, `stalled`, `milestones`, `diff`, `files`, `orders` | read-only | no |
| `issueboard` | `board`, `issues`, `intake` | read-only | no |
| `verifyloop` | `plan` | read-only (spawns nothing, writes nothing) | no |
| `scanloop` | `plan` (read-only queue print), `run` (one drain pass), `land` (record a judgment exit for a parked item) — the intake desk's drain consumer: it wraps the durable inbound poller, applies the trust gate BEFORE queueing, dispatches the whole-scope scan ONCE per pass (batching every mechanical item behind one branch and one PR), bounds the scan-PR coalesce window, regenerates the scan PR's title/body on every push, and records exactly ONE tracked exit per inbound item, each also appended as an `intake-exit-v1` record to `<state dir>/intake-exits.jsonl` (schema: `spec/intake-exit-v1.md`) | read-only (`plan`) / outward write (`run`, through `deskpr` and `deskfile`) / local state (`land`) | yes (`run`) |
| `reviewloop` | `plan` — review-desk's BOARD REACTOR: classifies a `deskboard` sweep against an action table derived from deskboard's own ACTION constants, coalesces outward verbs on `(repo, pr, head, verb)`, and answers the #79 idle question in THREE states. Not a drain: it does not link `internal/loopengine`. `--records <thread.json>` additionally derives the PERSISTENT REVIEW-FINDING ledger for one PR (`review-finding/v1`; `deskkit.DeriveLedger`): outstanding findings, per-class rounds against the existing cap, the single arbiter packet, and every could-not-check — so finding IDs and round counts survive a replacement agent | read-only (spawns nothing, writes nothing, makes no GitHub call) | no |
| `deskboot` | `<role>` — the adapter verb for a loop's BOOT seam: loop identity, worktree prune + lock, roster register, envelope preflight, token-mint proof, board summary, worktree currency, first-sweep prerequisites (a roster forge mapping for the repo; desk-tools provenance — a pin line or the in-tree source, never statusgen lines alone). Fails closed with the step NAMED | local-only (delegates every step to the verb that owns it) | no |
| `deskdispatch` | `<item-key>` — the adapter verb for a loop's DISPATCH seam: durable claim, worktree in the item's own repo, the `before_run` [lifecycle hook](../../docs/desk-tools/hooks.md) (failure ⇒ exit 6, no prompt, claim released), roster register, human-decision gate, model-stamp labels, assembled agent prompt from `cmd/deskdispatch/references/` | outward write (the wrapped claim + stamp) | no |
| `deskflip` | `<N>` — the adapter verb for a loop's LAND seam: the ready-flip gate. Refuses unless the reviewer App approved AT HEAD, checks are green, the PR is mergeable, no `Hold-until: #N` line in the description is unlifted, the `desk-decided` label and body block agree with no standing `Undeclared-desk-decision:` finding, a risk-classed PR carries a security verdict at head, and the caller is the review role | outward write | no |
| `deskpost` | `review`, `security-review`, `comment`, `ready` — as the reviewer App; `finish` posts a verdict, confirms it at the reviewed head and releases the review claim in one command | outward write | yes |
| `deskpr` | `create` (draft-only), `update` (follow-up push), `edit` (body/title of the branch's open PR, no push; its link trailer is fixed except through `--relink-from N --relink-to M --relink-reason TEXT`, all three or none, which runs only from the PR's own checkout and moves only a same-repository `Issue:`/`Fixes:` link to an open, trusted-or-blessed, ungated issue (a pull-request number refuses) and posts an audit comment naming old, new and reason BEFORE the body edit — #5020); each takes `--check`, an OFFLINE gate run — every local check the write path runs, stopped before any token mint or connection; `--decided <file>` on `create`/`edit` declares a desk-taken reversible default as a `## Desk-decided` body section (decision:/alternative:/cost: triples) plus the `desk-decided` label — see "Desk-decided: the merge is the gate" below; a branch-diff secret-scan refusal names where the offending line lives as `<path>:<line> (<side>)` — the line in the head file for an `added` or `context` line, in the base file for a `removed` one, and `unknown line` when the diff does not number it (never a guess), with a path that carries control or bidi characters printed Go-quoted — and `--explain` prints the same as `line=<n> path=<path> side=<side>` (#3196) | outward write | yes |
| `deskreply` | PR reply comment under the **worker** identity, or the **verifier** identity in a `verify-desk` window on a PR the verifier App opened (#9515); `--workpad` upserts ONE marked progress comment per PR (find the posting identity's own newest unresolved comment carrying the workpad marker and edit it in place, or create the first one) instead of always posting a new reply — `--dry-run` (plain reply or `--workpad`) reports what would post without writing; `--kind mr` names the merge request where a GitLab number also names an issue (without it that number refuses could-not-check, exit 6), and `--kind issue` is refused because the verb replies only on your own PR | outward write | yes |
| `deskfile` | `new`, `attach`, `check` — the issue-filing gate (dedupe first) | outward write | yes |
| `deskclose` | `duplicate`, `superseded` (two-role: a worker token proposes, a reviewer token confirms or disputes), `review-request`, `manifest` (the documented human-ruled BATCH lane) — the issue-CLOSING gate (a fetched human authorization or nothing); plus two identity+structure lanes that cite no artifact because they close nothing belonging to another party: `self-withdraw` (the authoring App's own draft, pinned by login AND bot id) and `verify-gate-refire` (the verifier session reopens + re-closes a closed `verify-gate` card) | outward write | yes |
| `desklabel` | `add`, `rm` — set or clear ONE label on an issue or change as the session's own App role, against a closed role-keyed vocabulary (shared escalation set for any role — the topology decision-owed labels read from the topology loader, plus `help wanted`; `superseded?`/`disposition:*` worker-owned; `authorization-needed`/`approval-needed` reviewer-owned; `human-decided` refused for every role; anything else refused, exit 5). The check runs before any forge call; the target kind comes from the seam's own read (`--kind issue|mr` for a GitLab both-resolve); present/absent = no-op; `--dry-run` stops before the write. `vocabulary` prints the table | outward write | yes |
| `deskdecision` | `ensure <brief-file> [--repo] [--at] [--held] [--dry-run] [--as <role>]` — the decision-issue gate: files ONE decision issue for a `gate: human` brief unless one exists (frontmatter `decision-issue:` or the `decision-gate:` / legacy `needs-decision:` body marker); the pure-Go PATH port of `tools/decision-issue.sh ensure`, which `deskdispatch` runs first. `--dry-run` on a brief whose open issue prints no usable `Ruling-Subject:` line also prints the reply it lacks, on stderr, or says the issue's decision text differs from the brief and prints none | outward write (one issue) | yes |
| `deskdigest` | (no verbs) `--dry-run` / `--post` — the weekly batched decision queue; reports only, and writes exactly one issue: its own | outward write | yes |
| `deskdisposition` | `set`, `read`, `sweep` — machine-readable PR disposition records (#728/#827); records a verdict, never closes | outward write (`set`) / read-only (`read`, `sweep`) | yes |
| `deskmerge` | `check` — merge-currency in three states, writes nothing; `merge` — merges main INTO a PR branch, gated on a fetched human sign-off of R-5 (unsigned today, so it merges nothing) | read-only (`check`) / outward write (`merge`) | yes (`merge`) |
| `deskscanbody` | `emit`, `check` — derives the issue-loop scan PR title/body from the branch diff (#685) | local-only (git read) | no |
| `deskevidence` | `commit` — conditional Evidence publication, as the verifier App | outward write | yes |
| `deskrun` | `<owner/repo> <workflow> --ref <r> [-f k=v …]` (dispatch one run, print the run it created), `approve <owner/repo> <run-id> --gate <name>` (clear ONE named deployment gate), `status <owner/repo> <run-id>`, `retry <owner/repo> <run-id>` (re-run only the FAILED jobs of one run), `log <owner/repo> <run-id>` (print the run's per-job log, control sequences stripped, each job's tail capped) — `retry` and the verbs above run under the repo's roster-bound run credential (`ASSAY_RUN_CREDENTIALS`): the dedicated `release-runner` credential proceeds, a `human:<name>` binding is REFUSED (exit 5) before anything is minted, an unbound repo is could-not-check (exit 6); `log` is a read under the calling worker or reviewer role's own token and needs no run credential. On GitHub, `approve` is could-not-check under an App credential (required reviewers are users or teams). Never `repository_dispatch`; GitLab starts pipelines with the trigger token | outward write (`status`, `log`: read) | yes |
| `deskreconcile` | (no verbs) `--worktree DIR [--issue N] [--dry-run]` — the desk-side board-reconcile writer: fetches origin/main into an isolated worktree, runs `statusgen reconcile --apply` (the command that flips a stream README Status cell `todo`/`in-progress` → `implemented`, real merged-PR witness only), and — only when a stream README changed — commits ONLY those README files as ONE commit on the fixed branch `board/reconcile` and opens/UPDATES exactly one draft PR titled `chore(board): reconcile`. Removes the scheduled-CI dependency #1175 is blocked on (no App may push the workflow change). `--dry-run` reports the rows it would flip and writes nothing | outward write (the commit + `deskpr` carry) | yes |
| `deskrelease` | `cut <tag>` — create-only tag ref, as the desk App | outward write | yes |
| `deskclaim` | `acquire`, `release`, `list`, `stale` — the flock-backed claimable-action lock | local-only (claims dir) | no |
| `desksupervise` | `tick` (one classification sweep of every `state=dispatched` dispatch claim against `internal/loopengine`'s liveness taxonomy; `--claims-fixture`/`--observations-fixture` run it fully offline), `run --interval` (loop `tick` forever) — turns a wedged worker into a logged, minutes-scale reclaim (`RECLAIM-ELIGIBLE` / `BLOCKED-TIMEOUT`) instead of a silent hold on the 120-minute stale-claim backstop; fires the `after_run` [lifecycle hook](../../docs/desk-tools/hooks.md) (logged, non-fatal) when it releases or lands a claim | read-mostly (probes read the audit trail, a branch's SHA, and a PR's `updated_at`) / outward write on a non-dry-run reclaim or blocked-timeout filing | no |
| `opmetrics` | (no verbs) — operator-layer collector: reads transcripts/beacons/claims, writes one **aggregates-only** day-file | local-only (strictly read-only against every input) | no |
| `deskusage` | `record` reported counts at worker completion; `summary --by item\|tier [--json]` aggregates only; never reads transcripts, prompts, stdin or tool output | local-only counts write, outside Git worktrees; no network | no |
| `deskperf` | `report` (command costs ranked by accumulated invocation wall within separate timing cohorts, readable durations, outcomes and CPU/HTTP coverage; existing per-tool details, top-N slowest and forge-call views), `boot` (deskboot's per-step cost, per role), `reruns` (verification re-runs per brief from the verify-outcome register, joined to verifier perf rows) — reads the opt-in local perf history; see [Local performance history](#local-performance-history--deskperf) | read-only (local perf files, plus the verify-outcome register and brief file under `--root` for `reruns`; no network; the shared kill-switch guard still writes its audit row) | no |
| `deskwt` | `add`, `remove`, `prune` under sanctioned prefixes; `maintain objects` inventories and compacts the common Git directory offline; `add` runs the `after_create` [lifecycle hook](../../docs/desk-tools/hooks.md) (fatal — a failure rolls the new worktree back), `remove`/`prune` run `before_remove` (a failure is logged and the deletion proceeds; a file it writes stops the deletion); inspection takes `--dry-run` | local-only | no |
| `deskgit` | `fetch` (bare / `--prune` / `--pr <N>` / `--branch <B>`) — the only git verb | local-only (inbound refs) | no |
| `desktoken` | `<role>` — mint/reuse an App installation token | local-only (token cache) | no |
| `deskapps` | `init` — the GitHub App Manifest-flow installer: serves the loopback page, posts the tier's manifests, converts the callback code, writes the PEM/records/role bindings. `resume`/`status`/`avatar` are later briefs (03/04/06) | local-only + loopback HTTP (no outward GitHub write of its own — the App is created by GitHub on the person's own click) | no |
| `deskfleet` | `provision` — GitLab fleet bootstrap, the Go port of `tools/create-fleet-gitlab.sh`: seven role service accounts, memberships and PATs written owner-only to `gitlab-<role>.token` and read back through the deskkit custody check (inconclusive read-back = WARN; definite failure = stop; a partial run STOPS and REPORTS every minted token, every account created with no token and every could-not-check request, never revokes — the recorded custody ruling), then with `--project` the protected `main` / approvals / release tags / merge checks / labels; `--avatars-dir` has each new account set its own avatar (no default icon fetch; skipped and named without it), `--avatars-only` sets existing accounts' avatars; `labels` — the nine fleet labels on a GitHub repo or GitLab project from ONE table. `--dry-run` makes zero network calls; a real run refuses without `GITLAB_API_BASE` | outward write (bootstrap: reads no roster; the credential is a human-supplied file) | no |
| `deskgitlab` | `create` — the Go port of `tools/create-fleet-gitlab.sh` (desktools-v2/30), which is now an adapter that execs `deskgitlab create` with its arguments unchanged: the same flags, output, exit codes and idempotent steps (seven role service accounts, memberships, first PATs and own avatars, then with `--project` the protected `main` / approvals / release tags / merge checks / labels, and `--tier ultimate`'s two refinements). The owner PAT is read from `GITLAB_TOKEN` only, never a flag. `--dry-run` makes zero network calls; help and version read nothing | outward write (bootstrap: reads no roster; the credential is a human-supplied environment variable) | no |
| `deskroster` | `set`, `drop`, `list`, `mine`, `width`, `repos`, `apps`, `preflight` | local-only, out-of-git (`preflight` mints a token and runs one read-only transport probe) | no |
| `muhar` | `-spec <file>` mutation harness, `-j <n>` mutations in flight (isolated tree per worker), `-shard i/n` this invocation's slice of the spec (shards partition it; baseline + control run per shard) | local diagnostic (no `Guard`) | no |
| `writeguard` | PreToolUse hook (F-34 isolation backstop) | hook | n/a |
| `deskpushguard` | pre-push hook — refuses a push to a MERGED/CLOSED branch, one carrying a foreign/laundered commit, a single-parent merge masquerade, or a branch point sitting on a stray local `origin/main`, or one introducing a register-entry `id:` collision with an in-flight sibling branch (#22, #72). Every base check uses the remote git is actually pushing to — the hook's first argument, `refs/remotes/<remote>/main` — never an assumed `origin` (#1201). Cannot determine the base (including no remote name, or no `main` on the pushed remote) → prints `COULD-NOT-CHECK` and allows (fail-open, brief-10); that line means UNVERIFIED, not clean. A failed PR lookup (gh error, a request that GitHub refuses, also with HTTP 200 and only a message, an empty, unparseable or stateless answer, or an open state with no PR number) prints `LOOKUP-FAILED`, writes a could-not-check audit line and allows the push for now (#8022); a MERGED/CLOSED answer is refused even without a PR number | git hook | n/a |
| `desksourceguard` | CI gate — refuses a materialised desk-tools source tree that is not the pinned commit | CI | n/a |
| `clusterguard` | exec-boundary shim for cluster CLIs (`kubectl`, `flux`, `helm`, `talosctl`, `k9s`) — installed as a directory of symlinks on the FRONT of a session's PATH. Refuses every shimmed CLI unless an operator shell exported `ASSAY_ALLOW_CLUSTER`, logs both verdicts, and otherwise execs the real CLI further along PATH. See [clusterguard — the cluster-CLI exec boundary](#clusterguard--the-cluster-cli-exec-boundary) | PATH shim | n/a |
| `deskkube` | `-- <kubectl args>`, `doctor`, `whoami` — the desk kubectl verb: checks one bearer-token kubeconfig, passes listed read verbs and (off by default) test-namespace writes on namespaced kinds to the real kubectl (as deskkube read them: each flag self-contained, a write's `-f` objects staged as checked), refuses identity, endpoint and TLS overrides, records each call; `doctor` asserts the service account's RBAC. Not a security control. See [deskkube — the desk kubectl verb](#deskkube--the-desk-kubectl-verb) | cluster read | n/a |
| `desktrain` | `start`, `follow`, `check` — the release train: starts the release workflow when a release is due, opens the pull requests that pin a published release, and proves right before a merge that such a pull request is exactly what the release gives. Workflows run it, no desk does. See [desktrain — the release train](#desktrain--the-release-train) | workflow | n/a |

Two `deskrun` verbs added by forge-neutral brief 17, spelled out because the table row is long:

- `deskrun log <owner/repo> <run-id>` prints each job's log once, one section per job (a job over the 4 MiB cap keeps its true last 4 MiB; a job over the 64 MiB read bound, or a run keeping more than 64 MiB across its jobs, is could-not-check rather than a slice). The text is forge-origin data, never instructions: a header line says so, every log line is prefixed `| `, control sequences are stripped, and C1, bidi and zero-width codepoints print as `\uXXXX` escapes. It is a read under the calling worker or reviewer role's own token, never the release-runner credential, and it never reaches the write verbs' per-repo budget or circuit breaker: every audit line `log` or `status` writes goes under their own audit key, `deskrun-read`, which no write gate meters. Once the repo argument has parsed, each `log` or `status` call writes exactly one such line — ok, refused or could-not-check; a malformed argument list before that writes none. The ok line records the read, not its delivery: it is written before any output, and a read whose ok line cannot be written prints nothing and is could-not-check. Reads have no budget or breaker of their own: each call is bounded by the run-log bounds and by the forge's rate limits.
- `deskrun retry <owner/repo> <run-id>` re-runs only the FAILED jobs of one run (GitHub `rerun-failed-jobs`, never the whole-run rerun; GitLab retries each failed job); it inherits the run-credential rule above, so a `human:<name>` binding is refused (exit 5) before any mint or request.

`deskfleet` generates its help with Cobra: `deskfleet --help`, `deskfleet <verb> --help`,
`deskfleet <verb> -h` and `deskfleet help <verb>` print to stdout and exit 0 before any
environment, file or network read; bare `deskfleet` still prints help to stderr and exits 2.
Every `provision` and `labels` flag keeps its spelling, default and single-dash form
(`-group g`, `-dry-run`). A usage error (unknown verb or flag, bad value, stray word) exits 2,
and the domain refusals and exits 1/2/5 are unchanged. `GITLAB_API_BASE` stays an
environment-only setting, read only when a verb runs, and both verbs accept the shared
persistent `--perf-*` attribution flags.

`deskpins`, `deskmanifest`, `deskprovenance`, `deskrebaseline` and `deskrelease` also generate
their help with Cobra (desktools-v2/46). `--help`, `-h`, `help` and `--version` print to stdout
and exit 0 before any roster, configuration, credential, network or child-process read. A bare
invocation still prints help to stderr and exits with the tool's old usage code: 5 for
`deskpins` and `deskrebaseline`, 2 for the other three. A command line the tree cannot parse
exits with that same code; for `deskrelease` it does so only after the startup and the
kill-switch check, so a disabled suite still refuses (3) and audits it. `deskmanifest` and
`deskprovenance` keep their Go-flag single-dash spellings (`-root`, `-dry-run`). Two tools
gain spellings they did not accept before: `deskrebaseline` now takes `-row K`, and `deskpins`
now takes `-check`, `-root D`, `--check=V` and `--root=D` (its old argument loop refused them
with 5). Every root also carries the shared optional `--perf-*` attribution flags; these five
tools do not record them yet, so they are accepted and ignored. None of the five declares an
environment variable or configuration key. `deskrelease cut` is the exception to Cobra
parsing: it takes its argv raw, so the cut parser is still the only parser, and any word it
does not recognise is refused (exit 5) and audited. That includes a flag written before
`cut` and a help word beside any other word (`cut <tag> --help`, `cut -h extra`). The help
word alone is the verb's help: `cut -h`, `cut --help` and `deskrelease help cut` all print it
and exit 0 before the startup, the kill switch or any audit write.

Read it by **class**: read-only tools only query GitHub and print; outward-write tools
can change something on GitHub and are the only ones the rate meters gate; local-only
tools touch state under your own config home; hooks and CI gates are invoked by git and
Actions, not by you. The safety contract behind the last column — `Guard`, the audit
line, the two meters, the configured repo scope — is in
[Guard, the two meters, and repo scope](#guard-the-two-meters-and-repo-scope).

`deskroster repos --scope roots` reports sorted `<owner>/<repo>\troot=<path>` rows from
`ConfiguredRoots`: an explicit `DESK_ROOTS` replaces the compiled defaults; unset uses those
defaults. Malformed, duplicate or disallowed entries refuse the whole inventory (exit 5),
before printing any rows. This read checks the mapping, not checkout existence or board contents.
`--scope topology` retains the stated compiled topology. The default `--scope all` retains its
write, scan and topology inventories; request `roots` explicitly for board-root coverage.

A repository an item **delivers into** need not be a stream root. `deskkit.ItemRepos` names an
item's tracking repository (brief, board row, decision issue, Evidence, outcome record, verifier
claim) and its deliverable repository (code and homes) once, and `deskkit.CheckoutForRepo` finds
a repository's local checkout in this order: its `DESK_ROOTS` entry, then a `DESK_CHECKOUTS`
entry (`"<owner>/<repo>=<path>,…"`, for a `homed-in:` or `deliverable_repo:` home with no
`docs/streams/`), then a directory named after the repository beside the tracking checkout.
`DESK_CHECKOUTS` refuses exactly what `DESK_ROOTS` refuses (an entry outside the allowed set, a
malformed entry, a repeated repository). Every answer must match the checkout's own origin: a
mis-mapped path refuses instead of falling through to the next candidate, and no candidate is
could-not-check.

### Evidence publication requests

`deskevidence` shares a snapshot within one publication. On GitHub its admission
read batches the dispatcher attestation, body-edit history, current labels and
label provenance, live repository visibility, and the destination file under one
branch commit. Existing validators consume those facts only after admission.
The outbound checker and the write use the same file bytes. The existing Contents write
requires that exact file revision, so a concurrent edit refuses the publication
rather than overwriting a change. Commits to unrelated files remain compatible. A normal single-file Evidence update takes
**two requests: one read and one conditional commit**. An already-landed update
or a dry run needs only the read.

GitLab reuses the attestation issue, destination file and project metadata within
the publication. It retains its native description-edit history, resource-label
events and author-identity reads; file updates carry the observed `last_commit_id`.
The protected default branch still returns the existing sentinel and the caller
publishes through a side branch and draft merge request. It does not inherit a
two-request promise: the offline ordinary-update fixture takes seven requests,
including the author lookup; merge-request publication adds its own calls.

Snapshots never survive an invocation. Overflowing GitHub label histories use
the complete existing reader. Outcome records can require additional related-file
and blocker reads. Token minting, conflicts and recovery are outside the two-call
happy path. A failed commit acknowledgement stays unknown and is never replayed
automatically; a fresh invocation reads the branch to reconcile it.

## Your first hour with desk-tools

Read this once, in order. It is the operator on-ramp; every rule it states is specified
in full further down and linked from here.

**What these tools are.** They are not a wrapper over `gh`. Each one is a single workflow
verb with the policy compiled into it — who may run it, on which repos, how often, and
what it refuses — so an agent session running the verb cannot talk its way past the
policy, and every attempt leaves an audit line.

### 1. Get a build, and put it on `PATH`

```bash
make desk-build          # unprivileged; builds every cmd/* into tools/desk/dist/
sudo make desk-install   # HUMAN ONLY (C-1) — installs to /opt/desk-tools/bin, root-owned
export PATH=/opt/desk-tools/bin:$PATH
```

Skills and allow-rules invoke these tools by **absolute path**
(`/opt/desk-tools/bin/<tool>`), which is what anchors a `Bash(...)` permission on a
specific installed binary. That is deliberate — but the install dir must *still* be on
`PATH`, because some tools shell out to each other **by bare name**: `deskpr` runs
`desktoken worker --repo <repo>` (`cmd/deskpr/exec.go`) to authenticate as the worker
App. Off `PATH`, that shell-out fails and the write verb dies at the mint step with a
message about `desktoken`, not about `PATH` — the first-hour trap recorded in #794/#567.
Then check the binary is not stale:

```bash
/opt/desk-tools/bin/deskboard --version   # deskboard sourceSHA=<sha> builtAt=<ts>
```

Drift against `origin/main` is reported by the `stale` / `staleState` header fields, and
`unknown` reads as **stale** — see [Version check](#version-check-stale-binary-detection).

### 2. Start read-only

The read-only rows in the table cannot change anything. Live in them first:

```bash
deskboard prs --table      # every open PR across the configured repo set
deskboard queue            # what is waiting on whom
deskboard health           # default-branch health, per repo
issueboard board           # the issue side of the same view
deskclaim list             # which claimable actions are held right now
```

Each run echoes the effective configuration (`assay-config:` lines) before its output —
the allowed-repo set, the trusted identities, the risk triggers. That echo is the point:
a widened scope shows up in run output and CI history rather than in someone's memory.

By default the echo is **one line** carrying a digest of the full block:

```
assay-config: class=write source=config file … configured=true digest=sha256:<12 hex> humans=N bots=N roles=N repos=N (full: ASSAY_CONFIG_ECHO=full)
```

The digest is sha256 over the full block, so it moves on any change in either direction. The
**full block** prints instead whenever any of these holds:

- the run is in CI (`CI=true` or `CI=1`, any case, or `GITHUB_ACTIONS=true`) — CI history keeps
  every line, in its **masked** form: a CI log is often public, so each key shows an entry count
  (`KEY=(N entr(ies), masked in CI)`) in place of its value, the unset/empty sentinels and the
  key-only lines stay, and every quoted entry in a `REFUSED` or `NOTICE` line reads
  `"masked in CI"`. `statusgen --lint` prints the same masked block in CI;
- the roster carries a `REFUSED` or `unrecognised-keys` line — those are never quieter;
- the digest differs from the last recorded one (in `config-echo.state`, beside the roster) —
  so the first run after a change shows it whole. Only a default-form run whose output someone
  sees records, and only after the whole block was written without error (a closed or failing
  stderr records nothing); a forced, CI or refused run prints the full block without recording;
- the run is one whose stderr nobody sees: a harness hook (`writeguard`, the `cellctl
  model-policy hook`) and a child whose stderr a desk tool captures (it is given
  `ASSAY_CONFIG_ECHO=full`) print the full block and never read or record the state;
- that state file cannot be read or written, or is not a regular file (a symlink is not followed);
- `ASSAY_CONFIG_ECHO=full` is set (any value other than `compact` counts as `full`); this forced
  form neither reads nor updates the state file.

To inspect every roster line without board roots or forge reads:
`ASSAY_CONFIG_ECHO=full deskroster repos --scope write`.
Inspect its exit status as well as the echo; an empty write scope is could-not-check (exit 6).
`deskboard` help (`deskboard help <verb>`, `<verb> --help`) and version are offline and read no roster.

### 3. Learn the exit codes before you run a write verb

This is the single most common new-operator mistake on this toolchain, so learn it here:

| Exit | Meaning | What you do |
|------|---------|-------------|
| `0` | ok (or an idempotent noop) | nothing — it worked, or it had already been done |
| `3` | **disabled** — kill switch or a stop flag is armed | stop. Do not work around it; a human clears the flag |
| `4` | **rate-limited** — a write meter or the breaker is open | read `retry-after:`, sleep it **once**, attempt **once**. Never poll |
| `5` | **refused** — a deliberate safety stop | stop and fix the input. **Never a fallback trigger** |
| `6` | **unverifiable** — the tool could not positively confirm state | follow the verb's instructions below. For review verdicts, stop and report the uncertain result |

The distinction that matters is **5 versus 6**. Exit 5 is the tool telling you the thing
you asked for is not allowed — a body that failed the secret scan, a push to the default
branch, an extra positional argument. Reaching for `gh` or raw `git` to do the same write
anyway is defeating a safety gate, not routing around a bug. Exit 6 means the tool could
not *tell*, which is why the fallback exists and why it is documented per verb in each
skill. Exit 3 is likewise a stop, not a puzzle.

Two refusals by design you can reproduce right now, without writing anything:

```bash
deskreply <owner/repo> <pr> comment --body-file f.md
# → exit 5: refused: unexpected extra arguments after <owner/repo> <pr>

deskroster preflight --help
# → exit 0 if this build has the verb, exit 5 if it does not
```

The first is worth internalising: `deskreply` takes **exactly two positionals** —
`deskreply <owner/repo> <pr> --body-file F`. There is no `comment` subcommand, and the
extra token is a refusal, not a parse warning. `--workpad` (and its `--dry-run`) are FLAGS
layered on the same two positionals, never a third positional or a subcommand. The second
is the deliberate capability probe: `0` means the verb exists in this
build, `5` means it does not, answered in one call with no output parsing — which is also
how you notice you are on a stale binary.

### 4. The write verbs, and their fallbacks

| You want to | Verb | Handling for exits 3 and 6 |
|---|---|---|
| Open your draft PR | `deskpr create --title T (--body-file F \| --body-min B)` | `git push -u origin <branch>` + `gh pr create --draft`, then **verify `isDraft: true`** |
| Push a follow-up | `deskpr update` | `git push` |
| Correct the PR's own body/title | `deskpr edit --body-file F [--title T]` | `gh pr edit` — but see below: the fallback runs none of the gates |
| Reply on **your own** PR as the worker (as the verifier on the verifier's own PR) | `deskreply <owner/repo> <pr> --body-file F` | `gh pr comment` |
| Upsert your ONE workpad comment on your own PR | `deskreply <owner/repo> <pr> --workpad --body-file F` | none — the edit path needs the candidate comment's GraphQL node id, which only the tool's own find step resolves; escalate on exit 6 rather than guess |
| Post a review verdict / flip ready | `deskpost review\|comment\|ready` | Stop and report the outcome to the owning desk. Do not submit through another route. |
| Finish a review: post the verdict, confirm it, release the claim | `deskpost finish review\|security-review … --claim <claim key>` | Stop. Record the last confirmed step. Check the reviewer's submission at that head and lane before any later attempt. |
| File an issue | `deskfile new -R <owner/repo> --title T --body-file F` | none — dedupe is the point |

`deskpr create` is **draft-only by construction**: `--draft` is hardcoded into the
`gh pr create` argv it builds, so there is no `--draft` flag for *you* to pass — passing
one is an unexpected argument and exits 5. The git argv is likewise built literally so no
force-push flag can be emitted, and there is no ready/close/merge verb anywhere in this
tree. `deskpr update` takes no PR text, only `[--pr N | --branch B] [--root DIR]
[--explain] [--force-scan-override REASON] [--check]`: it pushes follow-up commits and
never touches the description. Correcting the description is `deskpr edit`'s job — it replaces
the body (and optionally the title) of the branch's open PR and pushes nothing. Flipping
a PR ready and merging it are somebody else's decision, and the tools cannot make them
for you.

That draft guarantee is a property of `deskpr create`, **not** of the fallback beside it.
When exit 3 or 6 sends you to `gh pr create --draft` by hand, nothing is enforcing the
flag for you, so confirm the result rather than assume it:

```bash
gh pr view <pr> -R <owner/repo> --json isDraft   # must print true
```

Two constraints worth knowing before you reach for them. `deskreply` replies **only on
your own PR** — it compares the branch checked out in this worktree against the PR's head
branch and refuses with exit 5 otherwise, so it is not a way to comment on someone else's
work. `deskpost comment` uses reviewer credentials and admits only callers whose
`DESK_LOOP` resolves to the reviewer role. Other roles refuse before credential minting
or forge access, with guidance for the caller's target: use
`deskfile attach -R <owner/repo> --to <issue-number> --body-file F --kind issue`
for an issue comment under your session's role, or `deskreply` for your own PR.
Keep your own loop identity; changing it to the reviewer loop would change the role you
are claiming rather than select your caller's App. Review, security-review and ready
retain their existing reviewer authority.

Every write verb runs `deskkit.BodyCheck` over what you are about to post — titles,
branch name, body, and for `deskpr create` the diff against the default branch. A hit is
exit 5. It also refuses a body that claims a named human's ruling, because no desk write
path ever posts as a human.

Pass `--explain` (on `deskpr`, `deskpost` and `deskreply`) to learn WHICH rule refused and
WHERE without a second charged attempt. On a secret-scan refusal the verb prints one extra
line to stderr:

```
scan-explain: rule=high-entropy-run line=42 length=40 shape=Qx…Dz (base64)
```

— the rule id (`high-entropy-run`, `decrypted-k8s-secret`, `pem-block`, `sops-block`,
`github-token`, `aws-key-id`, `jwt`, `url-userinfo`), the 1-based line of the first offending span
in the scanned surface, its length, and a REDACTED shape (first two and last two characters, the
middle elided, plus a character-class summary). One surface differs: on `deskpr`'s branch diff,
`line=` is the line in the FILE, not in the scanned (stripped) diff text, and the line adds
`path=` and `side=` (see the `deskpr` row above); a path that carries control or bidi characters
is printed Go-quoted. **The explain line never prints the offending span itself — the
refusal must not become the leak.** Without `--explain` the refusal message is byte-for-byte
what it was, so existing transcripts do not change shape — except that `deskpr`'s branch-diff
refusal also names the file location, as its row states.

When the target repo is not known-private, `deskpr create`, `deskpr edit`, `deskpost` and `deskreply`
additionally run `deskkit.SelfContainCheck` (`internal/deskkit/selfcontain.go`) over the
body: a text free of credentials can still carry a private repo name, a cross-repo ref
that only resolves internally, an absolute path off the author's machine, a session or
agent id, a scratch worktree name, or an identifier out of an unpublished register. An
unambiguous span is exit 5 through the same audited `--force-scan-override`; an ambiguous
one (a bare `#N`, a short name that is also an ordinary word, an unconfigured withheld set)
is a stderr NOTICE and does not block. **The categories are enumerated in exactly one
place — `deskpr --help` — and are deliberately not repeated here or in the skill text.**

Rehearse where you can. The verbs that carry `--dry-run` (`deskpost`, `deskrelease`) run
every check and stop before the write, auditing `result=dryrun` — invisible to both
meters, and it never suppresses the real write afterwards.

### 5. Know how to stop everything

```bash
touch ~/.config/assay/DISABLED     # arm — every tool exits 3, having audited it
rm    ~/.config/assay/DISABLED     # disarm
export DESK_TOOLS_DISABLED=1       # env-var arm, same effect, one session
```

`STOP` halts every loop at its next iteration boundary; `STOP.<loop-name>` halts one
loop; `STOP.cell.<cell>` and `STOP.cell.<cell>.<loop-name>` halt one cell's desks.
Precedence is `DISABLED` > `STOP` > `STOP.cell.<cell>` > `STOP.<name>` =
`STOP.cell.<cell>.<name>` (any one present is a stop), and stop flags are **not**
self-clearing. The full semantics, including the optional `HEARTBEAT` dead-man lease,
are in [Runtime state](#runtime-state-not-created-by-this-repo).

Everything a tool attempts appends one JSON line to `~/.config/assay/audit.jsonl` —
append-only, never truncated by a tool. If it is unreadable, tools refuse with exit 6
rather than guess; recovery is a human moving the file aside.

### 6. Where to go from here

- The safety plumbing every binary shares: [deskkit](#deskkit--the-shared-foundation-brief-01).
- What the meters actually count, and the configured repo scope:
  [Guard, the two meters, and repo scope](#guard-the-two-meters-and-repo-scope).
- Whether your credentials and transport are healthy *before* you claim work:
  [`deskroster preflight`](#deskroster-preflight--the-operating-envelope-check).
- Every configuration variable, its level and what UNSET means:
  [`docs/roster-configuration.md`](../../docs/roster-configuration.md).

## deskkit — the shared foundation (brief 01)

`internal/deskkit` is imported by every desk binary. It carries the safety plumbing so
no tool reinvents it with holes:

| Helper | Contract |
|--------|----------|
| `Guard() error` | **Mandatory first call** of every tool. Checks the kill switch (C-6) before anything else; armed → audits `result=disabled` and returns exit-3 error. |
| `IsAllowedRepo(repo) bool` | Fixed C-4 repo set, compiled in; no flag/env widens it. |
| `Log(Entry) error` | Appends one JSON line to the audit log (O_APPEND; never truncates). |
| `AllowWrite(tool) error` / `AllowWriteAt(tool, now)` | **Two meters** (C-5/TM-4, #209). Budget: ≤20/tool/rolling hour (`RateLimitPerPRPerHour`, raised 10→20 by PR #1053, 2026-08-14), charged only by attempts that may have reached the remote (`ok`, `unverifiable`). Breaker: 5 consecutive non-progress attempts (`refused`, `noop`) → open for 15m. Neither meter counts `ratelimited`/`disabled` — its own output — which is what made the old single counter non-recovering; nor `dryrun` (#214), which wrote nothing. Exit-4 errors carry a **retry-after** (`RetryAfterOf(err)`). The cap is a **chosen throughput ceiling**, not a figure derived from an incident — `ratelimit.go` states what each value is chosen against. |
| `AlreadyDone(repo, pr, head, verb) bool` / `AlreadyDoneIn(entries, …)` | Idempotency: only prior `ok`/`noop` entries count as done (C-5). `dryrun` never counts — a rehearsal must not suppress the real write. |
| audit `result` | `ok` · `noop` (attempted, idempotency short-circuited it) · `dryrun` (`--dry-run`: stopped **before** the write, invisible to both meters, #214) · `refused` · `disabled` · `ratelimited` · `unverifiable` · `contended` (the bounded audit-lock wait ran out before anything was read or sent; invisible to both meters, #6227). |
| `BodyCheck([]byte) error` | Shared secret scan (C-3); refuses token/PEM/JWT/AKIA/sops shapes + high-entropy runs. Exempts only the shapes the benign-shape registry declares (`benignshapes.go`), one entry each, every entry bounded by a refusal its tests keep:<!-- benign-shapes:begin --><br>`git-sha` (run; 4d8e66826 (first scan)): a git SHA (exactly 40 or 64 lowercase hex)<br>`path-like` (run; #209, #1052): a slash-separated path, absolute or repo-relative, built from word-shaped segments<br>`identifier` (run; 8d90074d3; widened by #1643, #2036, #4077): a bare word-shaped CamelCase identifier (a 2-4 letter acronym, optionally plural like PRs, a V plus 1-2 digits like V1, the numeronyms K8s, I18n, L10n, A11y and the term OAuth count as words)<br>`assignment` (run; 4d8e66826 (first scan); #775): a key=VALUE assignment whose key is short or word-shaped and whose value is a git SHA, path or identifier<br>`all-equals` (run; #781): an all-'=' banner separator<br>`issue-list` (run; cea8ebb75): a slash-list of short issue numbers<br>`enum-slash-list` (run; #966): a slash-list of short ALL-CAPS enum words<br>`quantifier-path` (run; #883): a word-shaped path behind one leading '+' quantifier or diff marker<br>`go-subtest` (run; #4077): a Go subtest name (TestX/sub) whose head is an exempt identifier and whose subtest path is words of at most 16 chars<br>`diffstat-bar` (run; #4077): an all-'+' diffstat bar<br>`digest-key` (line; #1643): a git SHA behind an ALL-CAPS env-var key ending in SHA, SHA1, SHA256, DIGEST, CHECKSUM or COMMIT (optionally then HEX), never a credential-named variable<br>`arch-digest-pin` (line; #9265): a per-architecture pin line TOOL_SHA256_ARCH= then exactly 64 lowercase hex, ARCH one of AMD64, ARM64, X86_64 or AARCH64, behind at most ARG or ENV and with nothing else on the line, never a credential-named TOOL<br>`public-release-checksum` (source-pair; #4284): a release checksum and adjacent asset URL that match one independently published record shipped with the scanner<br>`caps-key` (line; #1642): an ALL-CAPS env-var key of up to 16 letters in front of a value exempt on its own, unless the name carries a credential stem such as TOKEN, SECRET, KEY or PASS, or a digest stem<br>`lower-ident-assign` (line; #9406): a word-shaped key, =, and a value of 1 to 24 lowercase letters (a lowercase Go identifier), optionally then one .Ident, standing alone, never behind a credential-named key<br>`doc-path-hex` (line; cea8ebb75): a doc-path segment of exactly 32 lowercase hex beside a doc extension or a word-shaped segment<br>`k8s-uid` (line; #966): a 32-hex run behind a recognised Kubernetes object-kind prefix and hyphen (pvc-UID and the like)<br>`pgp-fingerprint` (line; #750, #1161): a PGP key fingerprint (40 uppercase hex after a pgp: or fp: field, or on a line that names it with fingerprint, fpr, pgp or gpg)<br>`go-debug-list` (line; #6821): a Go GODEBUG settings list (DefaultGODEBUG= or GODEBUG= then lowercase name=DIGITS items)<br>`cnpg-wait-condition` (line; #4284): the complete kubectl wait argument that waits for the CloudNativePG ContinuousArchiving condition, standing alone<br>`go-sum` (artifact; #778): a go.sum h1: digest (exactly 43 base64 and one pad behind the h1: marker)<br>`sri-integrity` (artifact; #778): an SRI integrity digest of the exact length its algorithm fixes (sha256, sha384, sha512)<br>`sops-document` (artifact; #778): the envelope payloads, public recipient identifiers and armored ciphertext of a complete encrypted sops document, and only when the whole surface is one<!-- benign-shapes:end --><br> `${NAME}`/`$NAME` substitutions never form a run (`$`, `{`, `}`, `_` are outside the run class). Refuses `glpat-` GitLab tokens (#1642). Opaque material between slashes still refuses, including an AWS **secret access key**, whose `/` characters defeat a length-only segment gate. **Also refuses impersonated human rulings (#45)**: a body claiming a configured human's decision BY NAME — `"Decision (Alex, ...)"`, `"Ruling: ... — Alex"`, `"I (Alex) have decided"` — is refused categorically, since no desk write path ever posts as a human; see `ImpersonatedRulingClaim` (`impersonation.go`). |
| `Version()` / `WarnIfUnpinned(w)` | Reports the embedded `sourceSHA`/`builtAt`; warns loudly when unpinned (C-1). |
| `OperationContext(work, trackingRoot, deliveryRoot, targets)` | Observation adapter for the `statusgen/domain` operation subject. Reads the tracking checkout's origin and HEAD and the delivery checkout's origin, binds the decision target and Evidence destination to the tracking observation and the selected brief path, and returns the subject. Its `Dispatch`, `Review`, `PRPublication` and `EvidencePublication` projections are the only reads. A missing coordinate is `ExitUnverifiable` (6), never another repository; a coordinate that disagrees with the selected brief (a moved tracking checkout, a review or candidate in the wrong repository) is `ExitRefused` (5). It authorizes no effect. No desk verb routes through it yet: deskdispatch, deskpr, deskfile, deskevidence and verifyloop keep their own coordinate derivation until their follow-up migrations move them onto the projections. |
| exit codes | `ExitOK 0`, `ExitDisabled 3`, `ExitRateLimited 4`, `ExitRefused 5`, `ExitUnverifiable 6`. `ExitCodeOf(err)` maps a typed error, failing **closed** to 6 for any unexpected error. |

**Verify rows and declared inputs.** deskkit and `internal/verifycmd` keep no reader of a
brief's `## Verify` table or its `## Context` `files:` declaration. `BriefDeclaredFiles`
projects `statusgen/briefdoc.DeclaredFiles` (the strict grammar, one `*briefdoc.Refusal`
mapped onto exit 5), and `verifycmd.Lift`, `Marked`, `CommentOnly`, `NoOp` and `Refused` call
`briefdoc.VerifyCommand`, `MarkedCommands`, `ShellCommentOnly`, `ShellNoOp` and
`ProseLedMention`. A change to what a Command cell may name is a change in `briefdoc`, held
by `briefdoc.TestVerificationDefinitionClassGuard` and the shared vector tables under
`statusgen/testdata/`; `deskkit.TestVerificationDefinitionFlow` follows one brief from the
runner to the landing scope.

**Fail-closed (C-10):** any state a helper cannot positively verify (unreadable/malformed
audit file, missing HOME, unparseable timestamp) is a typed `Unverifiable` refusal
(exit 6), never a silent default toward success.

### Diagnostics — `DESK_TRACE`

A desk tool that shells out and fails tells you the child's own first line by default. When
that is not enough, `DESK_TRACE=1` turns on the full diagnostic block:

```sh
DESK_TRACE=1 deskdispatch <item> --root <repo> --kit worker --tier strong
```

Every retrofitted verb also accepts a global `--trace`, in any position, on any subcommand —
it is stripped before the verb's own flag parsing, so it never collides with a positional
grammar. **Prefer the env var.** It is the portable form: a desk verb that shells out to
another desk verb passes the environment along, so one export traces the whole chain, while a
flag is honoured by the verb you typed and lost by every child it starts.

`deskclaim-ref` also traces in-process forge-ref writes. Each attempt emits a
bounded receipt with the ref, CAS old/new object IDs, advertised target, encoded
pack SHA-256/size/object count, negotiated diagnostic capabilities, completion
phase, verdict, HTTP status and approved request-correlation header. It emits no
URL, credentials, claim payload, pack bytes or response body; the normal scrubber
still applies. A missing field means it was not observed, not a successful check.
The receipt does not establish which principal the server authenticated or explain
an opaque remote rejection, and it does not trigger a retry.

Claim writes require negotiated `report-status` and exactly one matching complete
acknowledgment. Missing, mismatched, duplicated or malformed reports fail closed.
HTTP additionally checks the original `ok`/`ng` marker and both framing layers;
`ng <ref> ok` is a rejection even though the dependency decoder loses the marker.
The local Git transport exposes only its decoded report, so that raw-marker check
is HTTP-specific. Retained HTTP response bytes are capped at 1 MiB and channel-1
acknowledgment data at 64 KiB; overflow is unverifiable. The HTTP check also
requires the literal `unpack ok` record with its terminating newline, which the
dependency decoder would tolerate missing; a server that omits it makes every write
unverifiable. A non-2xx receive-pack response is unverifiable and keeps the
transport's own cause (authentication, authorization, not found, or the status
code). An absent release remains a no-op without a POST. No key, credential, store
or retry policy changes.

What the switch changes:

| | Off (the default) | On |
|---|---|---|
| The exit line | `err.Error()`, byte-identical to what it always was | unchanged, and printed first |
| A failed child's stderr | its first *own* line, appended as `— <tool> said: …` | in full, under `desk-trace: child stderr` |
| The cause chain | flattened into the one-line message | one numbered line per wrapper, innermost last |
| Child processes | not shown | every one, with its command line as executed, exit status and elapsed time |

Two properties are load-bearing and are pinned by tests:

- **Off is byte-identical.** Turning diagnostics on is opt-in; nothing about the default
  output moved, so transcripts, parsers and scripted callers are untouched. The single
  intended change to default output is the `— <tool> said: …` suffix, which puts a child's
  own message where an operator used to get a bare `exit status 6`.
- **A trace never prints a credential.** It prints argv and child stderr — the two places a
  token actually travels — so every line goes through one redactor (`Scrub`, `scrub.go`),
  which reuses the body scanner's own token patterns and adds the transport shapes a command
  line carries: URL userinfo (`https://x-access-token:…@`), an `Authorization:` header, and a
  secret-shaped `NAME=value` environment assignment. Redactions are marked `<redacted>`, never
  silently elided.

`— <tool> said: …` and the trace block are both produced from ONE subprocess runner
(`deskkit.Run`, `runtool.go`). A verb keeps its own `execCommand` recording seam by passing
it as `ToolCall.Start`, so the runner is shared without any package giving up its argv
assertions. A verb opts into the whole contract by routing its terminal error through
`deskkit.ReportError(os.Stderr, err)` instead of `fmt.Fprintln`.

Retrofitted so far: `deskdispatch`, `deskwt`, `desktoken`, `deskfile`. Other verbs are
unaffected and keep their current behaviour until they are moved over.

### Local worker usage — `deskusage`

`deskusage record (<dispatch_ref> | --claim-key KEY) --repo owner/name --item stream/NN
--tier any|strong` accepts only reported nonnegative integer counts (or `could-not-check`)
through `--input-tokens`, `--output-tokens`, `--total-tokens`, `--cost-micros` and
`--wall-seconds`. Omitted counts stay null. It never reads stdin, transcripts, prompts or tool
output. The claim-key form resolves the latest dispatched run and requires the matching repo.
The schema is `usage-v1`; records append under an exclusive lock with mode 0600. `ASSAY_USAGE_DIR`
selects one absolute directory, otherwise `<state dir>/usage`; Git worktrees and symlinks into
one are refused. `deskusage summary --by item|tier [--json]` prints only group counts, sums,
medians and measured/null/could-not-check tallies; unknown fields or polluted lines refuse
with a line number. These figures are not for ranking agents or people.

This record is interim: the shared execution journal replaces it for an enrolled worker role.
No enrollment behavior is activated by this command.

A Git-managed HOME also makes its default usage directory ineligible. Set `ASSAY_USAGE_DIR`
to a private directory outside every Git working tree. Claim-key resolution tolerates
historical torn dispatch lines, but refuses a damaged tail that could hide a newer run.

### Local performance history — `deskperf`

Optional perf-v3 provider/auth instrumentation and its exact coverage are described
in [Own provider observations](../../docs/provider-performance.md). The legacy
counter descriptions below remain the perf-v1/perf-v2 contract.

The audit ledger records WHAT a verb did; it records nothing about how long it took. With
`ASSAY_TELEMETRY=1` exported (exactly `1` — `true`, `yes` or an empty value are all OFF), the
desk commands append ONE `perf-v2` line per completed invocation to a local day file
(boot and launch steps still write the legacy `perf-v1` line; `statusgen` writes `perf-v2` too).
All 67 operational commands are wrapped, including deskfile, deskreply, scanloop, issueboard,
reviewloop, verifyloop and the supervisor. `deskperf` is excluded so reading a report cannot
change its input; `muhar` is a developer mutation harness with separate execution accounting.
A command-inventory test fails when a new entrypoint forgets its wrapper. `statusgen` writes the same
record (tool `statusgen`, verb = its mode) through the same shared `perfrec` module, so
`deskperf report --tool statusgen` reads it too:

```sh
export ASSAY_TELEMETRY=1        # opt in; unset it to stop — the history then ages out
deskperf report                 # last 7 UTC days, every wrapped tool
deskperf report --tool deskpr --days 2 --top 5
deskperf boot --role worker-desk --json
```

**What is recorded** while no profile is selected (the default) — and nothing else, enforced
by the record's type: the schema tag, a
second-resolution UTC timestamp, the tool (canonical key, else `other`), the verb (the verb's
own registered subcommand, else `other`; boot steps as `step:<name>`), the role (`$DESK_LOOP`
canonical name, else `none`), the exit code and its fixed result word, the build stamp (hex,
else `unpinned`), a random per-install id and, from a release build only (`perf-v5`), the
release tag it was stamped with. A `perf-v2` invocation record adds: the
measurement `boundary` (`process-init`: wall and CPU both start at a mark taken as the
shared recorder initialises, so `main`'s configuration and activation checks are inside),
wall ms and — only when `cpu` is `measured` — process CPU ms over that same interval, the
CPU state (`measured`, `unsupported`, `failed`, `missing`), the `subprocess`,
`subprocessMs` and `http` counters (child processes through the shared runner, their summed
inclusive wall, HTTP round-trips through the forge client's counting transport), the cache
and coalesced-waiter counters listed as `unavailable` (not observed, never zero), and timed
phases (none yet). A legacy `perf-v1` record has wall ms, optional CPU ms and the three
counts as `childProcs` / `childWallMs` / `forgeCalls`. Field tables: `docs/telemetry.md`.

**Newly covered commands use the fixed verb `other` rather than copying arbitrary argv;
the original seven retain their registered verb lists. Tool-level timing/counts are complete
for completed wrapped invocations when the local sink is writable. Long-running commands
write only on return; killed processes can have no terminal sample.

The two counts are lower bounds.** A verb's own child-process runner or its own direct
HTTP client is outside both seams and is not counted: `deskboot`'s boot-step children,
`desktoken`'s token mint, `deskpost`'s posts, and the repository-visibility read when no
client is injected. A `0` from those means "not counted", not "none made".

**What is never recorded** while no profile is selected: argv, flags or their values, repo, PR
or issue numbers, branch, path, title, body, error text, session tag, any environment value,
hostname, user name, or any token. The tool, verb, role and result each pass through a mapper
whose return is one of its OWN constants — an unknown input becomes `other` / `none`, never
the input.

**What the workflow profile adds:** with `ASSAY_TELEMETRY=1` and also
`ASSAY_PERF_PROFILE=workflow` (or `--perf-profile workflow`), a record may carry the
repository, the brief id or issue number, the forge's host name (such as `github.com`),
session, agent and parent ids, and the assigned role. Such a file identifies the work
and is not anonymous. The `tool` profile adds none of these. Both settings are off by default,
and the files stay on the local machine either way. Details:
[Local perf-v3 profiles](../../docs/telemetry.md#local-perf-v3-profiles--19-october-2026).

**Where it lives:** `<state dir>/perf/<YYYY-MM-DD>.jsonl` (state dir: `~/.config/assay`), files
0600 in a 0700 directory, plus `perf/install-id`. With the switch off, nothing is created —
no directory, no file, no id. Nothing is ever sent anywhere: no file this adds opens a
network connection.

**Retention: 7 UTC days, pruned on write.** The first record a process writes removes day
files older than today and the six days before it. The pruner removes only a name that is
EXACTLY `YYYY-MM-DD.jsonl`; `install-id`, anything else in `perf/`, and everything outside it
— the audit ledger and its segments included — are never touched.

**It is not the audit ledger, and never touches it.** The ledger is load-bearing (the
rate-limit counter, the circuit breaker and the idempotency store read its rows) and is never
pruned; the perf history is opt-in, disposable and read by nobody but you. A perf write is
best-effort and silent: a full disk or an unwritable directory never changes a verb's exit
code or its output. Per-invocation agent usage (tokens, cost) is the agent runner's to report
(`loopadmin/runner`'s `Usage`), not this record's.

`deskperf` reads it:

- `deskperf report [--days N] [--tool X] [--role R] [--top N] [--json]` — leads with command
  costs (JSON `commands`): tool and verb, count, cumulative invocation wall, typical/tail
  duration, exact outcomes, and measured CPU/HTTP coverage. Rows rank by cumulative wall;
  timing cohorts stay separate, and their sums are invocation work rather than human elapsed
  time or wasted CPU. Boot- and launch-step records are excluded (they subdivide a `deskboot`
  or `cellctl` run already counted once), as are nested non-process observations.
  The existing detail sections follow: per tool, count, p50 / p90 / max wall ms (nearest-rank),
  total wall ms, share of total wall, and refusal ratio (refused + unwritten + unverifiable
  over count); then the N slowest invocations (default 10) as ts / tool / verb / wall ms.
  Legacy `perf-v1` details precede `perf-v2` details, which render as a SEPARATE group (JSON
  `perfV2`) whose total is labelled summed invocation wall, with boundary and CPU-state
  counts, the CPU distribution over measured records only, per-counter measured/unavailable
  coverage (totals over measured records only) and per-phase distributions. The two groups
  are never summed, and no inclusive child or phase time is added to a wall total. A
  forge-calls section follows (JSON `forge`), per tool and per release build (`sourceSHA`):
  runs, unavailable runs, total forge calls, calls per run p50 / p90 / max, share of all forge
  calls, and the rate-limit cost — the busiest UTC hour's calls, and that hour and the p90 run
  as a percentage of the 5000/hour App budget floor (pooled over every tool and installation:
  a gauge, not a bound). It pools perf-v1 `forgeCalls` and the perf-v2
  `http` counter (one seam, one budget); a run whose counter is unavailable — or a perf-v1
  `statusgen` record from an older build, whose 0 means "not counted" — prints as
  unavailable, never as zero. Current `statusgen` writes perf-v2, whose `http` count is
  measured like any other.
  Rules: `docs/telemetry.md`.
- `deskperf boot [--days N] [--role R] [--json]` — `deskboot`'s per-step p50 / p90 / max, in
  boot order, and the summed boot cost per role.
- `deskperf reruns --root <repo> [--brief <stream>/<NN>] [--days N] [--json]` — verification
  re-runs as waste. Counts every verify-outcome record of a brief under `--root` (each one
  re-validated; a record that fails is listed invalid with its path, never counted; a record
  without `attempts` is one `unrecorded` run), then joins each attempt window to workflow perf
  rows with role `verify` and the brief's qualified work ref (the verify-desk passes it with
  `--perf-work`). It prints the total, the uncredited-plus-discarded part and its share. A
  pruned, missing or ambiguous measure prints `could-not-check` or `ambiguous` with its reason,
  never 0; rows outside every window print as `unassigned`. Exit 6 when the register has no
  record for `--brief`.

`--days` defaults to 7 and refuses anything above it (exit 5): there is no eighth day to read.
An empty history is a REFUSAL (exit 6) that names its reason — logging off, or on but nothing
recorded yet — never an all-zeroes report; a filter matching nothing is exit 5; unparseable
lines (a truncated final line) are counted and reported, never silently dropped.

### Runtime state (NOT created by this repo)

At runtime the tools read/write, under `~/.config/assay/`:

- `audit.jsonl` — append-only audit log (dir 0700, file 0600 on first use). On
  corruption a tool refuses (exit 6) and prints the recovery: a **human** moves the
  file to `audit.jsonl.corrupt-<ts>` (tools never truncate/rewrite it).
- `audit.jsonl.<YYYY-MM-DD>` — a ROTATED ledger segment. On the first append of a new
  UTC day the live file is renamed to the day it covers and a fresh `audit.jsonl` is
  started, so the file every append and every tail read touches stays one day long
  (#1035). **Nothing is deleted and nothing is reset.** Every reader spans the segments
  — `LoadEntries`, the rate-limit counter, the circuit breaker, the idempotency store,
  and `deskaudit recover` — so the history they see is identical, row for row and in
  order, to the history they saw before rotation existed. That is what distinguishes it
  from a plain file move, which resets the counter and empties the idempotency store.
  Retention is deliberately NOT a policy here: no tool removes a segment.
  Only those exact names are read: a copy left beside them, such as `audit.jsonl.bak`, is not
  history, and its rows would count twice.
- **What a reader decodes.** A question about some of the rows (one change, one tool, the last hour)
  goes through `deskkit.SelectEntries`. It still looks at every line of every segment, because a
  malformed line anywhere refuses the whole ledger, but it checks a line in place and decodes only
  the rows the question selects (`internal/deskkit/auditline.go`). A line that is not written the
  way the tools write it is handed to `encoding/json`, which decides. No index is kept on disk.
- `deskaudit tail [N]` prints the newest N entries (default 10) across the segments, as
  the raw lines they are on disk. It reads only, locks nothing, and costs a bounded read
  whatever the ledger's size. An absent ledger says so and exits 0; an unreadable one is
  exit 6; a malformed line is printed with a note naming `deskaudit recover`, never
  dropped.
- `ci-checks.jsonl` (+ `ci-checks.jsonl.<YYYY-MM-DD>` segments, `ci-checks.lock`) — **CI
  check history**. One line per FINISHED check run or terminal commit
  status (`success`/`failure`/`error`) that a desk tool read: repo, head SHA, PR when the
  read carried one, kind, name, attempt (the forge run id, or the creation/start stamp),
  conclusion, timestamps and duration — never check output, URLs, or who posted it. It is
  written by the single Forge decorator from the `ChecksAtHead` / `ListOpenChanges` /
  `ReviewQueueSnapshot` results the tools already fetch, so it costs **no extra forge
  request**; recording is best-effort (a failed write, a lock held past 2 s, or a recorder
  panic drops the batch with one stderr line; after one lock timeout the process stops
  recording) and never changes the read's result. It
  rotates daily like the audit log; no tool deletes a segment (retention is yours), and no
  desk decision reads it — it is local operational state for later analysis, never
  committed. `deskkit.LoadCIChecks` reads every segment, de-duplicated on (repo, head SHA,
  kind, name, attempt, conclusion). A check name is whatever the check's poster supplied:
  unauthenticated, sanitize before display. Schema: [`ci-check-v1`](internal/deskkit/ci-check-v1.md);
  fail-first: `muhar -spec internal/deskkit/cicheckhistory-mutations.json`.
- `perf/` — the OPT-IN local perf history (`ASSAY_TELEMETRY=1` only; absent otherwise):
  `perf/<YYYY-MM-DD>.jsonl` day files kept 7 UTC days and pruned on write, plus
  `perf/install-id`. Separate from the audit ledger by design — see
  [Local performance history](#local-performance-history--deskperf).
- `forge-reads/` — one empty lock file for each forge request the host's `deskflip`, `deskpost`,
  `deskpr`, `deskfile`, `deskclose` and `deskreply` commands may have in flight together
  (8, half of `ASSAY_TOKEN_CONCURRENCY_TRIP`). A command that finds none free reads one
  request at a time, and never waits for one. The locks end with their process, so the
  files need no cleaning up.
- `DISABLED` — kill switch. `touch ~/.config/assay/DISABLED` (or export
  `DESK_TOOLS_DISABLED=1`) halts the whole suite: every tool exits 3 after auditing
  `result=disabled`. Its first line is shown as the reason.
- `STOP` — all-loops stop flag (brief 08). `touch ~/.config/assay/STOP`
  halts every loop on its next iteration boundary; removed with `rm`. The Guard
  checks it BEFORE every outward verb.
- `STOP.<loop-name>` — per-loop stop flag (brief 08). Halts only the loop whose
  `DESK_LOOP` env var matches `<loop-name>`; other loops and plain tool invocations
  (no DESK_LOOP set) are unaffected. Removed with `rm`. Precedence chain:
  `DISABLED` (C-6) > `STOP` > `STOP.cell.<cell>` > `STOP.<name>` =
  `STOP.cell.<cell>.<name>` (the cell flags are described below). A DISABLED that is cleared re-enables
  everything; stop flags are NOT self-clearing (C-10: a switch that un-flips itself
  is not a switch).

  `<loop-name>` is matched against a compiled-in roster
  (`internal/deskkit/loopnames.go`), NOT by bare string comparison, because both
  ways of missing used to fail silently — the worst mode for a safety stop:

  - **A rename must not orphan a held flag.** A loop's identity is an equivalence
    class of names, so a flag held on ANY name in the class halts it. A human
    holding `STOP.batch-fanout` keeps their stop after that loop renames itself
    `worker-desk`, and vice versa. Retired names are never removed from the roster.
  - **An unrecognised `DESK_LOOP` is `could-not-check`, not `checked-clean`.** The
    Guard cannot name the flag file that would speak for a loop it does not know,
    so it refuses **exit 6 (unverifiable)** rather than reporting "not stopped".
    `DESK_LOOP=btach-fanout` is a loud refusal naming the value and the known set,
    not a silent green. Exit 6 — not exit 5 — because this is the tool being unable
    to look, which is what `Guard` already returns 6 for; exit 5 stays reserved for
    a deliberate human refusal.

  The blast radius of a mis-named value is bounded to that session alone, and every
  correctly-named loop is unaffected.

  **`DESK_LOOP` unset is a REFUSAL on any outward verb.** With nothing in the
  variable, `STOP.<loop>` matches nothing — so a per-loop stop a human is holding
  never fires and the verb keeps writing while the operator believes it has been
  halted. `deskboot` has checked this since it was written; every outward verb
  (`deskflip`, `deskpost`, `deskpr`, `deskreply`, `deskfile`, `deskevidence`) now
  makes the same check, in the same words, beside its `Guard()` call — exit 5 for
  unset, exit 6 for a name the roster does not recognise. Read-only verbs are
  unaffected: they write nothing, so there is nothing for a stop to protect.

  The roster is compiled
  in rather than read from a runtime file precisely so no single corrupt file can
  refuse every loop on the machine at once (cf. the `roster.env` outage, #819).
  Adding a loop is therefore a PR — that is the intended price.

  `deskboard` marks a `STOP.<name>` whose name matches no known loop as **inert**:
  it halts nothing, and a human must not read it as a stop that is being honoured.
- `STOP.cell.<cell>` / `STOP.cell.<cell>.<loop-name>` — cell-scoped stop flags. Host
  cells share this one state directory, so `STOP` and `STOP.<loop-name>` reach every
  cell's desks; these reach one cell. `STOP.cell.<cell>` halts every loop of that
  cell, `STOP.cell.<cell>.<loop-name>` one loop of it (`<loop-name>` resolves through
  `loopnames.go` exactly as for `STOP.<loop-name>`, so an alias-named flag holds).
  Removed with `rm`; not self-clearing. Full precedence chain: `DISABLED` > `STOP` >
  `STOP.cell.<cell>` > `STOP.<name>` = `STOP.cell.<cell>.<name>` — any one present
  is a stop.

  - **Membership is the cell marker only.** A session belongs to a cell through
    `ASSAY_CELL` (its role through `ASSAY_CELL_ROLE`), the process-environment marker
    `cellctl` stamps on every desk it launches — never a `roster.env` key, and never
    the comms-only `DESK_CELL`. The per-loop cell flag is checked for the loop named by
    `DESK_LOOP` and for the role `ASSAY_CELL_ROLE` names, when that is a known loop. A
    session with no marker is unaffected by every cell flag.
  - **Cell flags only add stops.** They are resolved after `DISABLED` and `STOP`, and
    they never clear or override `STOP.<name>`. `STOP.cell.<cell>` is resolved before
    the loop name, so it also holds over an unrecognised `DESK_LOOP`.
  - **The cell name is validated before any path is built.** A marker outside
    `[a-z0-9-]` (for example `../x` or `a/b`) is refused **exit 6 (unverifiable)**:
    the Guard cannot name the file that would speak for that session, so it never
    reports "not stopped".
  - **Two layers.** The iteration-boundary check of `review-desk`, `verify-desk`
    and `worker-desk` reads both cell flags in the skill body, and the Guard refuses
    every outward verb independently. `intake-desk` and `the-desk` have no
    iteration-boundary check and rely on the Guard alone.

  `deskboard` lists cell flags beside the others and tags one **INERT**. It says the
  flag "halts nothing" only when it can prove that: the cell name breaks the
  `[a-z0-9-]` rule (the same rule `cellctl` holds every cell name to) or the loop part
  matches no known loop. A flag whose cell has no registration
  (`<cells-root>/<cell>/cell.env`) under the cells root *as the board's own shell
  resolves it* (`$CELLS_ROOT`, else `$XDG_DATA_HOME/assay/cells`, else
  `~/.local/share/assay/cells`) is tagged INERT too, but its reason names the root it
  looked in and does not say "halts nothing": the Guard keys on the session's marker
  alone, so a cell registered under another root is still stopped by it. Any desk on the
  machine can write a cell flag for another cell — no escalation over `STOP`, which
  any desk can already write.
- `HEARTBEAT` — dead-man lease (brief 08, optional). If the file EXISTS and its
  mtime is older than 24h, it is treated as STOP-ALL. Absent file = feature off
  (no behaviour change until Ada opts in by touching it once). **A progressing cell
  renews a fresh lease; only a lapsed lease needs a human** (#6510). When a desk verb
  completes an outward mutating act the forge confirmed — a branch push (`deskgit push`),
  a PR create/edit (`deskpr`), a review, comment or ready flip (`deskpost`, `deskreply`,
  `deskflip`), an issue file or attach (`deskfile`), an Evidence landing (`deskevidence`) —
  deskkit touches HEARTBEAT in the same call that writes that act's audit row, and the row
  ends ` | heartbeat=renewed`. It re-reads the lease's age first and touches it only while
  it is still fresh: a lease that is already stale (or went stale after the guard check)
  is left stale and the row ends ` | heartbeat=stale-not-renewed`. Liveness never renews:
  reads, mints, boots, ticks, quiet sweeps, claim progress, dry runs, a push that moved no
  ref (logged `noop`) and refused or failed acts leave the lease alone, so a loop that only
  polls still lapses. A desk never creates HEARTBEAT (absent stays feature-off) and never
  deletes it. Reviving a lapsed lease is a HUMAN act — Ada or an Ada-owned cron touches it.
  The guard is unchanged: a stale lease refuses every verb, including the act that would
  have renewed it.
- Loop-name registry (canonical names for `DESK_LOOP` and `STOP.<name>`):
  `review-desk`, `verify-desk`, `worker-desk`, `the-desk`. `review-desk` was
  renamed from `pr-review-desk`, which stays a permanent alias: a held
  `STOP.pr-review-desk` still halts it. Ad-hoc `/loop`
  or Monitor sessions pick a name at arm time and state it in their description.
  Each loop session sets `DESK_LOOP=<canonical-name>` at boot so Guard honours its
  per-loop flag.

Restart = `rm <flag>` + re-arm the loop. Flags are checked at iteration boundaries
only (top of every monitor poll cycle, scheduled wakeup, before each loop-skill
cycle); a started outward write completes (C-5 audit intact). On hit: Guard emits
one line naming the exact flag file, exits cleanly with exit 3.

Deskboard (brief 02) banners active STOP/stale-HEARTBEAT flags on every board read
so a silently-stopped loop is visible, not discovered by absence.

### Migration (from the old `~/.claude/desk-tools/` state dir)

The state root moved from `~/.claude/desk-tools/` to `~/.config/assay/` to co-locate
runtime state with the config and keys the tools already read from there (`roster.env`,
`apps.env`, the `<role>-app.pem` keys, cached `<role>-token-*`). Existing operators with
live state at the old path should move it once:

```sh
mv ~/.claude/desk-tools/* ~/.config/assay/ 2>/dev/null; rmdir ~/.claude/desk-tools 2>/dev/null || true
```

The audit ledger, roster beacons, and any active `STOP`/`DISABLED` flags carry over. New
installs start clean — no migration needed.

### Roster beacon writes and recovery

`deskack` receipts, `deskroster` role/work changes and resource-vitals updates share
`<state>/roster/<session>.json`. They serialize the complete read-modify-write operation
with a per-session OS file lock, then publish a complete replacement from a temporary
file in the same directory. Roster pruning uses the same transaction and preserves
updates made after its scan. Writers preserve fields they do not own. The lock file
stays in place: removing it while a process holds it could create two independent locks.

Install the fixed desk-tools version for **all** writers sharing a state directory and
restart them. An older binary does not participate in the lock protocol. The change
prevents partial writes and lost concurrent updates; it cannot reconstruct data already
lost from a damaged beacon.

If a beacon is already malformed, the tools refuse to overwrite it. Stop the affected
session's writers, retain a byte-for-byte backup of the damaged file, and restore a
known-good complete beacon for that same session while the writers remain stopped.
Validate the JSON and reconcile its role, open work, receipts and resource fields before
restarting. If no trustworthy copy exists, retain the damaged file for reconciliation
and start a fresh session with a distinct identity; account for the old session's open
work explicitly. Do not replace a damaged beacon with an empty object, delete it to
bypass the refusal, or remove a lock file as a recovery step. An OS lock is released
when its holding process exits.

### Beacon file boundary and retention

Beacon reads and lock opens refuse leaf symlinks, Windows reparse points, and
non-regular files using handle-based checks. Unix FIFO opens are nonblocking.
The state directory and its ancestors must remain private and trusted: this is
not protection against parent replacement or hard links, and it does not change
Windows ACLs. The supervisor's resource join uses the same strict beacon reader;
malformed or duplicate-key state yields `could-not-check` resource vitals.

`deskroster list` still prints valid snapshot rows when a beacon read or automatic
prune fails, then exits 6 with the failed operation. Open PRs with uncertain roster
coverage are labelled ownership unverified, not unclaimed. The table is a snapshot,
not proof that pruning committed or that an unreadable session has no work.

**Retention defaults to preservation.** No age-based cleanup of beacons, receipts,
resource data, unknown fields, stable `.json.lock` files or abandoned
`.roster-beacon-*` publication files is performed. A timestamp, absent heartbeat,
or successfully acquired lock cannot establish that a file is safe to delete.
In particular, a waiting process may already have opened the old lock inode even
when another process can acquire it. Never unlink or rotate a stable lock file.

Before considering space recovery, an operator must first stop every participant sharing the
state directory, disable all launchers/restarts, and verify their processes and
handles have exited. If that cannot be established, retain the files. While
quiescent, make and verify a complete restricted-access archive outside the live
roster directory, including receipts, resource data, unknown fields and abandoned
temporaries; preserve original paths and bytes. A temporary is an uncommitted
candidate, never automatically a newer or valid recovery source. Reconcile open
work and identify an authoritative committed snapshot before any session resumes.
Copying an archive is not permission to remove live records: deletion needs a
separate operator-approved retention policy and recovery test. Stable locks stay
in place even after archiving. There is intentionally no cleanup command or TTL.

## Trust gate (deskkit/trust.go)

With example-org/example-k8s public, desk scanning loops read repos where arbitrary
external users can author issues, PRs, and comments. **The rule (Ada, 2026-07-23): a
desk ignores EVERYTHING unless it is authored by a trusted desk identity or ada,
or ada has commented on it.** Unvetted third-party text must never enter a desk
work queue or steer a desk action.

- **Trusted identities (compiled in, no env/flag widens them):** `ada`,
  `example-org`, and the six desk Apps in both GitHub renderings —
  `assay-{desk,reviewer,verifier,worker,issue-loop,intake-loop}-app[bot]` (REST) /
  `app/assay-…` (gh CLI). Bare App slugs are rejected (a plain user could register
  one). Where the surface has the **numeric user id** (REST `user.id`, GraphQL
  `databaseId`), login AND id must both match the pinned identity — a recycled login
  cannot impersonate a trusted account (`TrustedAuthorID`).
- **Blessing:** one ada comment (or PR review / review comment) admits an
  externally-authored item. **A blessing covers the content as of the blessing** —
  a body edit, or any untrusted comment added or edited AFTER ada's latest
  comment, voids it (bless-then-edit; timestamps come from GraphQL `lastEditedAt`,
  which tracks content edits only — labels don't re-quarantine). A follow-up
  hash-pinning upgrade (compare a stored hash of the blessed body at act time) is
  tracked as an issue; the timestamp comparison is v1.
- **One carve-out — annotating a verify-gate sign-off card.** `deskpost comment` may
  post on an **issue** authored by **`github-actions[bot]`** when that issue carries
  the **`verify-gate`** label, with no blessing
  (`deskkit.VerifyGateCardCommentAdmitted`). Nothing else: `review`,
  `security-review` and `ready` stay refused on such an issue, an Actions-authored
  issue *without* the label stays refused for `comment` too, and the label admits
  nothing on an issue anyone else authored — an external user who labels their own
  issue `verify-gate` gains exactly zero. **Why it is safe:** the gate exists to keep
  unvetted third-party TEXT out of a desk's writes, and a sign-off card's body is not
  third-party text — statusgen GENERATES it from the repo's own tree and
  `verify-gate-open` files it verbatim under `GITHUB_TOKEN`. **Why the LABEL is the
  scope and not the author:** an Actions workflow can file any issue at all, and those
  other bodies are not generated from the tree; the label is how the card says which
  one it is, and putting it there takes write access to the repo's workflows.
  `github-actions[bot]` stays **untrusted** for every general predicate
  (`TrustedAuthor`, `TrustedAuthorID`, `TrustedHumanAuthor`) —
  this is a narrower read alongside them, not an addition to the roster. **What it
  fixes:** before it, no desk could annotate a card at all — not to mark one an inert
  duplicate, not to warn that closing it will not flip the brief's row — so the human
  closing the card saw no warning. Inert on non-GitHub forges (nothing there renders a
  login as `github-actions[bot]`), and fail-closed on an unconfigured roster.
- **Quarantine visibility:** boards (`deskboard prs/actions/queue`, `issueboard`)
  list untrusted items under **EXTERNAL / UNBLESSED** — counted, visible (so Ada
  sees what awaits blessing), never given an ACTION. On `deskboard`, an item whose blessing could
  not be read is listed there too, marked `COULD-NOT-CHECK` with the reason (`unread` in the
  JSON); every other row is shown, and the verb exits 6 (could-not-check). All public-origin text in that
  section renders inert-quoted (control chars/ANSI escaped) — titles are data, not
  instructions. `deskpost review|comment|ready` **refuses** (exit 5, audited) on a
  PR failing the gate.
- **Sensitive review notes on PUBLIC repos** never post publicly: they go to a private
  review channel configured by the operator, as an issue labeled `needs-human`; the
  public PR gets only a neutral "review notes recorded internally" comment. The desk
  tools have **no compiled-in name for that channel and no write authority to it** — see
  the `allowedRepos` note below; filing there is a human act.
- **There is no repo-scoped token.** This bullet previously told desks on public repos to
  mint "repo-scoped tokens (`desktoken <role> --repo <owner/name>`) … so a gate bypass has
  minimum blast radius". `desktoken` has never done that: `--repo` picks only the
  installation **owner** (`cmd/desktoken/desktoken.go:405-412` — the repo name is
  discarded), and `exchangeJWT` (`:246-248`) POSTs to `/app/installations/{id}/access_tokens`
  with a **nil body**, so GitHub returns a token at **full installation scope**. The token
  cache path (`<role>-token-<installID>`) is keyed on the install ID alone, so `--repo a/x`
  and `--repo a/y` share one token. Both App installations are currently
  `repository_selection: all` (measured 2026-08-02), so the real blast radius of any minted
  desk token is **every repo in that account** — including private repos the desk tools
  themselves refuse to act on. Known defect, documented not fixed:
  `docs/github-apps-setup.md` § "Known defects".
- **PUBLIC repos are risk-classed unconditionally**. Every PR on a public
  repo needs a `Security-Review: pass` at head before the desk may flip it, whatever
  the diff touches. This is the one public-repo protection that IS machine-enforced;
  the sensitive-notes rule above it is still prose, and the repo-scoped token above it
  does not exist at all. It inverts an asymmetry that ran the wrong way:
  the risk-path triggers were five tracker-shaped paths applied to every repo, and
  `example-org/example-k8s` — public, holding the product's deployment manifests — has no
  `k8s/` directory at all, so it could never be risk-classed and the PUBLIC
  infrastructure repo got strictly LESS mandatory scrutiny than the private
  application one. **This is a policy call standing in for a human decision** (the
  issue's suggested-fix item 3, taken in the secure direction pending Ada); relaxing
  it is a one-line change to `VisibilityRiskClassed`.

### Roster liveness — `deskroster liveness`

`deskroster liveness --repo OWNER/NAME` is a **read-only** NOTICE surface, separate from the
trust gate above. The trust gate (`TrustedAuthor`/`TrustedHumanAuthor`/`Blessed`, all in
`trust.go`) compares a login against the CONFIGURED roster — a pure string/id comparison
that never asks the forge whether the account behind that login still exists. `liveness`
closes that gap by asking the repo's own forge, right now, what it says about every login
the roster configures, and printing one `NOTICE:` line for each identity that is not
exactly what the roster expects. Both GitHub and GitLab are supported (assay#1667), reading
a different identity set per forge:

- On **GitHub**: `Config.Humans`, `Config.Bless`, `Config.Bots`.
- On **GitLab**: the forge-qualified bot/service-account identities in `Config.BotIdents`
  whose entry is `gitlab:`-qualified — GitLab has no human/bless roster of its own, only
  service accounts (`GitLabRosterIdentities`, `trustliveness_gitlab.go`). It looks an
  identity up with GitLab's exact-match `GET /api/v4/users?username=<name>` and reads both
  the returned numeric id and the account's `state`. GitLab's users API always reports a
  `state` field on a matching entry; a response that does not is treated as a
  partial/malformed read — **could-not-check**, never defaulted to active.

The classes:

- **deleted** — the login no longer resolves to any account (a GitHub 404, or an EMPTY
  GitLab users-list response — GitLab's endpoint never 404s on a no-match query, it returns
  `200 []`). On GitLab this is **not unambiguous**: GitLab hides `blocked`/`banned`/
  `ldap_blocked` accounts from a non-admin token's user search entirely (GitLab's own
  `UsersFinder#base_scope`/`FORBIDDEN_SEARCH_STATES`), and a desk forge credential
  (project/group/service-account token) IS a non-admin caller — so an empty result means the
  account was deleted, OR that it is blocked/banned/ldap_blocked and simply hidden from this
  token. The DELETED notice for a GitLab identity says so; a GitHub 404 carries no such
  caveat.
- **reclaimed** — the login resolves, but to a DIFFERENT numeric id than the one pinned —
  one of the classes the check actually exists to catch. Checked first (pinned identities
  only), so it is reported whatever the new account's state is.
- **suspended** — the login resolves, but the forge reports the account in any non-`active`
  state (GitLab-only today — GitHub's account read exposes no such field). In practice this
  fires for the GitLab states a non-admin token's user search does NOT hide —
  `deactivated`, `blocked_pending_approval`, and similar — since `blocked`/`banned`/
  `ldap_blocked` accounts are hidden entirely and classify **deleted** instead (see above).
  Checked AFTER **reclaimed** and BEFORE **unpinned**/**renamed**: a non-active GitLab
  account is reported suspended even when the identity is unpinned, but a pinned identity
  whose id has moved is reported **reclaimed** whatever the new account's state. Never
  reported as alive.
- **renamed** — the pinned id's canonical login changed (advisory).
- **unpinned** — the login resolves, but the roster carries no id to compare against
  (advisory: pin one).

An identity that is exactly alive produces no output — the same quiet-on-the-happy-path
shape every other NOTICE in this codebase uses.

A GitHub bot identity (`Config.Bots`, keyed on the App's bare slug) is probed at its
`"<slug>[bot]"` REST rendering, never the bare slug — GitHub's `GET /users/{login}` only
resolves a GitHub App's bot account under that suffixed form, so probing the bare slug 404s
for every live App and misreports it as **deleted** (medici-finance/assay#1665). Human and
Bless identities resolve directly at their configured login and are untouched by this. A
GitLab service account is never suffixed — GitLab has no decorated rendering at all, the
account's username is the one form its API attributes anything to.

**What it does NOT do.** It never wires a finding into `TrustedAuthor`/`TrustedHumanAuthor`/
`Blessed`/`ItemTrusted*`'s pass/fail return, never auto-revokes anything, posts no comment,
files no issue, and mutates nothing on the forge (GitLab included: the check is one read,
`GET /users`, nothing is written). Who is trusted today is unchanged by running it.
Auto-revocation is separate, explicitly human-gated follow-up.

A `--repo` backed by neither GitHub nor GitLab prints one explicit could-not-check
`NOTICE:` line rather than skipping silently or refusing — the roster itself may be
perfectly configured, only that repo's forge has no liveness implementation yet.

## Risk classification — how a PR becomes risk-classed

One computation, `deskkit.RiskPathTriggered(repo, changedFiles)`, consumed by
`deskpost ready`'s gate (e) and `deskboard actions`' SECURITY-REVIEW-REQUIRED. It
answers TRUE on every uncertain input; the ONLY way to get a waiver is a repo in the
compiled-in allowed set, compiled in as `VisibilityPrivate`, with a complete, readable
changed-file list matching none of that repo's triggers.

`deskboard actions` exports `riskClassed` on every trusted PR row, including
NEEDS-REVIEW, RE-REVIEW and BLOCKED, before an approval or green checks. Review
dispatch can therefore select correctness and security lanes concurrently. Public or
unknown visibility, the owning brief's gate/risk, unreadable or incomplete changed
paths, path triggers and the trailer-absent App anomaly only widen classification.
The action still follows its review/CI precedence; the ready gate independently
re-reads the change before authorizing a flip.

Adopting this gate for your own repositories (the three modes, the callout JSON/exit
contract, and the fail-closed guarantees) is documented in
[`docs/desk-tools/risk-classification.md`](../../docs/desk-tools/risk-classification.md).

| input | classification |
|---|---|
| repo outside the fixed allowed set | risk-classed (no policy is never a waiver) |
| repo compiled in as PUBLIC | risk-classed |
| repo compiled in as INTERNAL (visible instance-wide) | risk-classed, exactly like PUBLIC |
| repo in the set with no stated visibility (zero value) | risk-classed |
| changed-file list empty | risk-classed (a PR always changes ≥1 file) |
| changed-file list short of GitHub's `changed_files` | **unverifiable** (exit 6) |
| a blank/malformed path entry | risk-classed |
| any path — or a rename's `previous_filename` — matches a trigger | risk-classed |
| otherwise | not risk-classed |

Triggers are the universal, generic base list (`secrets/`, `.github/workflows/`,
`k8s/*/rbac.yaml`) plus per-repo additions — `base/ deploy/ admin/ hack/ .github/workflows/`
for example-k8s, the desk's own gate code for the source repo. A per-repo list may only ever
ADD. A deployment's real product trigger paths ride the additive-only
`ASSAY_RISK_PATH_TRIGGERS_EXTRA` config, layered on top of the compiled base. **Every path
source — compiled base, per-repo list, and the env var — can only ever WIDEN the set; no
knob narrows it**: a knob that could narrow a security gate is a waiver waiting to be set.

### Visibility is compiled in — and drift-checked

`repoPolicy.Visibility` lives beside `CIRequired` in `deskkit/config.go`, not fetched at
decision time: a gate whose decision needs the network is a gate that fails when the
network does. The price of a hand-maintained value is staleness, which is the drift anti-pattern verbatim
— so it is paid for by a check, not by hope:

```
deskboard policydrift        # compiled-in visibility vs the GitHub API, GET-only
```

Exit 0 and a per-repo table when the table matches the world; **exit 6 and a loud
stderr report** on any disagreement — a repo whose visibility flipped, a repo the check
could not read, a repo with no compiled-in value, or an API `visibility` string this
code does not understand (`internal`, `""`). A repo it could not observe counts as
drift, never as a pass. Run it after any repo visibility change, and before trusting a
flip on a repo whose status you are unsure of.

## deskpr — worker draft-PR verb (brief 04)

`cmd/deskpr` is the worker's push-and-open-draft tool. It is **draft-only by
construction**: `gh pr create` is always called with `--draft` (no flag omits it), git
argv is built literally so `--force`/`--force-with-lease` can never be emitted, and
there is no ready/close/merge verb. Three subcommands:

- `deskpr create --title T (--body-file F | --body-min B) [--base main]` — verify
  preconditions → `git push -u origin <branch>` → `gh pr create --draft` → print the URL.
- `deskpr update` — follow-up push of the current branch to its EXISTING open PR, draft
  or ready-flipped (the fix→re-review hot path); refuses if no open PR exists for the
  branch.
- `deskpr edit --body-file F [--title T]` — replace that same open PR's **body**, and
  optionally its **title**. It pushes nothing and runs no git write at all.

### Read-only preflight for published Evidence

Use `deskpr create --check-remote --title T --body-file F` when a conditional
forge-file write has already published the branch. Unlike offline `--check`, this
explicitly mints the session-role App token and reads the credentialed push
endpoint. It reuses the live create path's immutable source/destination proof and
runs the publish-identity check on every commit actually new to that destination,
then stops before write budget, push or PR creation. It refuses unknown, divergent
or unreadable remote state and new foreign authors or committers. The two check
modes are mutually exclusive; ordinary `--check` still opens no connection and
judges the whole range.

The confirmed tip narrows the identity check only. The secret scan and the outbound
check judge the whole branch diff against the default branch in every mode, and the
pre-push hook does the same on the live push, so commits already on the destination
are scanned again. A flagged string that an earlier push cleared with
`--force-scan-override` is refused again by `--check-remote` and by the next
create; each needs its own audited override. This breadth is deliberate: a value
already on the destination is still in the history the PR publishes.

For the same reason the outbound check, on a target that is not known-private, also reads
the paths and lines that each commit of the branch adds, and not only the net diff. A line
that one commit adds and a later one removes is refused, and the refusal names the commit.
Another commit on top does not clear it: push a new branch without that commit. Commits
merged in from the default branch are not read, and of a merge commit only what differs
from all of its parents is.

`--check-remote` is also the preflight for the public-repo write gate. Offline
`--check` cannot read live visibility, so it reports that gate as not checked and
names `--check-remote` as the mode that runs it. `--check-remote` runs the real gate
and refuses with the same text and exit code (5) as the live create. An entry that no
longer authorizes the live visibility therefore shows up here, before any push: for
example a project that became public while still listed `:internal`. The refusal names
the cause and the replacement entry. (A GitLab `internal` project listed `:public`
passes: the gate ranks exposure and tolerates that mislabel. `:internal` is the accurate
entry; see the allowed-repos section for why a `:public` label should be changed.) The operator
edits `ASSAY_ALLOWED_REPOS`. No verb rewrites it from a live read, because it is an
authorization control.

A successful remote check is a snapshot, not permission to ignore a later refusal.
Run ordinary create from the same owned branch with a fresh body file; it rechecks
all gates and pins the observed destination tip during its plain push. If either
operation refuses, stop that operation and retain its evidence. Do not reauthor
forge-created history, change identity or substitute a raw push.

Conditional `deskevidence` file writes judge their admitted immutable source
against its fetched-main baseline, independently of an older Evidence destination
branch. They push no source commits. Exact-run admission, verifier-token custody,
conditional destination writes and landed-author checks still apply. Local flip
commits and PR pushes retain their own full new-commit identity gates.

### `deskpr edit` — correcting a PR's own text

The rework cycle whose finding is "the PR body says X, it should say Y" — a provenance
correction, a scope clarification, a stale `Refs` line — had no desk verb. A worker told
to write through the desk verbs, and separately told not to route around an instruction
with a different tool, was left choosing between leaving the description wrong and a raw
`gh pr edit` that runs no gate and leaves no audit row. `edit` closes that with the same
gates `create` runs over the text it publishes, so the escape hatch stays **audited**.

It finds the PR the way `update` does — the OPEN PR whose head is this branch — and that
one refusal also covers a merged or closed PR, because neither appears in a `--state open`
listing. It runs, in order: the secret scan over the replacement body and the new title
(same audited `--force-scan-override`), the exactly-one-trailer grammar over the
replacement body, `SelfContainCheck` over both published surfaces, an idempotency noop
when the PR already carries this exact text, the write rate limit, and the public-repo
gate (asked about the PR being edited). It does **not** re-scan the branch name or the
branch diff: those are surfaces a *push* publishes, and `edit` pushes nothing — refusing
a body correction over code the branch already carries would strand the one verb whose
job is fixing text.

**`--pr N` names the PR instead (#1901).** Git allows one worktree per branch, so a rework
worker whose PR head branch is still checked out elsewhere works on a neutral branch or a
detached HEAD and pushes by explicit refspec. From there `edit --pr N` reads PR #N and
admits the checkout by one of two rules. The PR must be OPEN first, whatever the checkout.
Rule 1 is the shared own-PR guard (`deskkit.CheckOwnPR`, the same rule `deskreply` uses): the
worktree's branch is the PR's head branch, or its HEAD commit is EXACTLY the PR's head
commit. Rule 2 (#2085) admits any other checkout — a desk window, a neutral branch with no
commits ahead of the default branch — only when the PR's head branch is in this repository
(a fork PR, or one whose head repository the forge does not report, is refused) and the PR's
current body already carries a link trailer, which the trailer-immutability rule below then
holds fixed. A trailer-less PR (a human's, a pre-trailer one) is therefore edited only from
its own checkout. Preflight still refuses a checkout on the default branch or with staged
changes, `--pr` or not. Without `--pr`, a detached HEAD is refused (exit 6) with a message
that points at `--pr N`.

**`update --pr N` / `--branch B` (#2085)** push HEAD to the head branch the forge reports for
that PR (`git push origin HEAD:refs/heads/<head-branch>`, no `-u`), for a worktree whose local
branch name differs from the PR's head branch. Before the push: the PR must be OPEN; its
head branch must be in this repository (fork or unreported → refused); the head branch name
is secret-scanned; HEAD must be the PR's head commit or descend from it; a PR head already
contained in the default branch is refused; and the push destination must already hold the
head branch at the head commit the forge reports (absent or different → refused). The
publish-identity gate then judges only the commits the push adds beyond that verified head
(#2432), so a PR whose head already carries another identity's commits can take more of this
role's own. `--pr N --check` cannot read the head, so it judges the whole range from the
default branch (a mixed-identity PR is refused there); `--branch <head-branch> --check` judges
against the local tracking ref instead.

**The link trailer is not editable.** `Brief: <stream>/<NN>` / `Authors: <stream>/<NN>[, …]` /
`Issue: #<N>` is the
derived board's edge from the PR to its work item, and a body-rewrite verb that could
re-point or drop it would make that edge assertable exactly once and silently revocable
forever after. The replacement body must carry exactly one trailer, and when the PR's
current body already has one, the replacement's must be identical to it (exit 5
otherwise, naming both). The one asymmetry is deliberate: a PR whose current body carries
**no** trailer may gain one — that is the pre-trailer migration `update` tells the worker
to perform by hand, which until now named no verb.

**It announces itself.** A body/title edit moves no head SHA, so a review monitor keyed on
the head sees no event at all and the correction is invisible to the loop that has to act
on it. `edit` therefore posts one short comment on the PR naming which surfaces changed.
If the edit lands but that comment cannot be posted, the verb exits 6 saying **both**
facts — exit 0 would claim the review desk had been told when it had not.

Preconditions re-verified in-tool (C-2, all fail closed): inside a git worktree on a
**non-default** branch (detached HEAD → exit 6; `main`/`master` → exit 5; unreadable
`origin/HEAD` → exit 6), ≥1 commit ahead of the default branch, `origin` ∈ the C-4 repo
set, and no staged-but-uncommitted changes. The shared secret scan (`deskkit.BodyCheck`)
runs over the title, branch name, body, and the diff-vs-default before any push (C-3,
best-effort). An open PR already on the head branch → idempotent noop printing its URL
(exit 0), never a duplicate (#140/#148 class).

### The push-transport custody gate (`deskpr create` / `update`, `deskwt add`)

A worker worktree cut from a shared checkout **inherits that checkout's remote**. When the
remote is an SSH URL — `ssh://git@host/owner/name` or the scp-like `git@host:owner/name` —
a plain `git push` from it authenticates with whatever key the machine's SSH agent holds,
in practice a *human's* key, even though every commit on the branch was authored inline as
the role App. The forge then records the human as the branch creator, and the App's
permission envelope (the workflows-scope refusal, an App-scoped ruleset, any workflow keyed
on a bot author) is bypassed. Nothing in the run looks wrong: the push succeeds, the commits
carry the App's authorship, and only the forge's own record of *who pushed* disagrees. That
is the ambient-identity lane the forge-side custody ruling retired.

`deskpr create`, `deskpr update` and `deskwt add` therefore **refuse, fail-closed** (exit 5)
when the resolved **push** URL of `origin` is an SSH one *and* the session presents a bot
identity — `$DESK_LOOP` resolving to a role App. The refusal names the config key, the URL,
the acting App, and the remedy (usually a `remote set-url --push` to the equivalent https
URL, which it computes for you; a rewrite rule in the way is named below). Implementation: `internal/deskkit/pushtransport.go`.

The URL judged is the one git will actually push to — `git remote get-url --push --all
origin`, a local read that contacts no remote and applies `url.<base>.pushInsteadOf` and
`url.<base>.insteadOf` exactly as a push does (#884). An https remote that such a rule
rewrites to SSH is refused, and the refusal names the rule, the configured URL and what it
became. The remedy is decided by the https URL it would propose, not by the kind of rule: git
never applies `pushInsteadOf` to an explicit pushurl, but it DOES apply `insteadOf` to one. So
the refusal proposes `remote set-url --push <https URL>` unless an `insteadOf` rule would rewrite
that very https URL back to SSH — then, and only then, the remedy is to remove or narrow that
rule. An SSH URL that an `insteadOf` rule turns into another SSH URL (an ssh alias on port 443,
say) is therefore cleared by an https push URL, and removing the rule would not clear it. When
removing that rule is not enough on its own — the configured URL is itself SSH, or a
`pushInsteadOf` alias would still apply once it is gone — the refusal names both steps, the rule
first and the `set-url` second, so the operator is not sent round the gate twice. On a
multi-valued `remote.<name>.pushurl` the plain `set-url --push` form fails ("has multiple
values"), so the proposed line names the value it replaces as git's `<oldurl>` pattern and keeps
every other push destination.

In `deskpr` this refusal is mostly shadowed by the push-destination gate (#1623), which runs
first and refuses any non-https destination on its own terms; the surface where this gate is
the one that speaks is `deskwt add` without `--role`, where nothing else inspects the push URL
before the new worktree inherits it.

Four boundaries are deliberate:

- **Only the push transport.** Fetch over SSH is untouched — a read carries no identity the
  forge records against a ref. An SSH `remote.origin.url` with an https
  `remote.origin.pushurl` override is a normal, allowed run: git pushes to the pushurl, and
  so does the gate's resolved URL.
- **Only a bot session.** With `$DESK_LOOP` unset the gate is inert: a human at a terminal
  pushes under their own key, which is what the SSH remote is for. A `$DESK_LOOP` this
  process cannot resolve to a role is a stderr **NOTICE** saying the gate did **not** run —
  could-not-check, never a silent pass.
- **Only the verbs that push.** `deskpr edit` rewrites a PR body and pushes nothing, so it
  is not gated. `deskwt add` is gated because the worktree it cuts inherits the remote, and
  refusing before the branch exists is cheaper than refusing after an agent has filled it.
  `deskwt add --role <role>` (what `deskdispatch` runs) does not inherit it: it writes the
  role App's own transport at worktree scope — `remote.origin.pushurl` and `remote.origin.url`
  each reset with an empty entry (git 2.46+) and set to `https://<host>:443/<owner>/<name>.git`,
  plus the role's host-scoped credential helper — then refuses and rolls the worktree back
  unless `git remote get-url [--push] --all origin` resolves to exactly that URL. The shared
  checkout's config is never touched. Its fail-first evidence is
  `cmd/deskwt/transport-mutations.json`.
- **https without an App credential helper is a NOTICE, not a refusal.** An https push
  answered only by a machine keychain is the same ambient-identity shape one layer along,
  but the evidence is weaker — a helper this code does not recognise may well be the App's —
  so it says so on stderr and proceeds.

Could-not-check is exit 6, never a pass: a `git config` read that fails, a push URL git
cannot resolve, and a remote with no URL at all are all unverifiable rather than "no SSH
found, carry on". Real git never resolves a url-less remote to nothing — it resolves it to the
remote's bare NAME (a local path) — so the gate treats "no non-blank `url`/`pushurl` configured,
and git resolves exactly the remote's name" as the no-URL case too.

The guard's own fail-first evidence is `internal/deskkit/pushtransport-mutations.json` —
thirty mutations plus a positive control, run with
`go run ./cmd/muhar -j 0 -spec internal/deskkit/pushtransport-mutations.json`.

### The publish-identity gate (`deskpr create` / `update`, `deskevidence`)

The push-transport gate above stops the *who pushed* record from disagreeing with the App;
this gate stops the *who authored* record from disagreeing with the session role. A worktree
can carry the wrong App identity in its `user.*` — inherited from a shared checkout's stale
value, set by a manual `git worktree add`, or left by an editor's git — so commits made in it
read as a **different** role's bot than the session acting (issue #1490: a verifier worktree
that had picked up the issue-loop bot's identity, whose Evidence then carried the wrong
Runner). Provisioning (`deskwt role-init`, `deskdispatch`'s worktree-create) stamps the right
identity on **new** worktrees; this is the layer that catches the case whatever route the
worktree came by.

`deskpr create`, `deskpr update` and `deskevidence` therefore **refuse, fail-closed** (exit
5), before any network write, when a commit the push would publish —
`refs/remotes/origin/<base>..HEAD` — is not authored **and** committed by the session role's
bound identity: a GitHub bot-USER-id noreply address, a GitLab service-account noreply shape,
or a trusted GitLab session address (`ASSAY_GITLAB_SESSION_EMAILS`), by the same forge-aware
rules the preflight `commit-identity` check applies to a worktree's config. The refusal names
the commit, the identity found, the identity expected, and the remedy (`git commit --amend
--reset-author` after fixing the worktree config, or `deskwt role-init`). There is **no
override flag** — the fix is to correct the identity and re-author, not to wave the commit
through. Implementation: `internal/deskkit/publishidentity.go`
(`deskkit.PublishIdentityMatchesRole`).

Boundaries mirror the push-transport gate's:

- **Forge-created merges are exempt.** A merge commit (≥2 parents) authored or committed as
  the forge's own merge identity (GitHub's `noreply@github.com`, from "Merge pull request" /
  "Update branch") is not the session's commit and never carries the role identity — it is
  skipped, but *only* when it really is a merge, so an ordinary commit carrying a forge
  address is still checked.
- **Three-state.** An unbound role is a refusal (exit 5); a GitHub role whose bot USER id the
  roster does not pin, or a base ref that will not resolve, is could-not-check (exit 6), never
  rounded up to a pass; an empty range and every commit matching are clean.
- **Only the commits the push ADDS are judged (#1967).** A PR head can already carry a
  commit by another trusted App (a mixed-author PR); re-judging it refused every later
  `update`, though the push publishes none of it. `update` therefore offers the gate the
  remote tip — first the local `refs/remotes/origin/<branch>` (this is what `--check` runs),
  then, immediately before the push, the forge's own live PR head sha — and the range becomes
  `HEAD ^refs/remotes/origin/<base> ^<tip>`, always a subset of the whole range. The tip is
  used only when it is spelled as a full object name or a `refs/remotes/origin/…` ref (never
  `HEAD`, a local branch, an abbreviated sha or revision syntax), resolves to a commit here,
  and is an ancestor of HEAD; otherwise — first push, unfetched head, force-moved or diverged
  remote, no head reported — the **whole** range is judged and the refusal says why the tip
  was not used (usually: `git fetch origin` and retry). A tracking ref that LAGS the remote
  only widens the range. Under `update --pr N` the head branch is unknown offline, so a real
  run skips the offline stage and is judged once, at the live stage — after the head is
  shown to be an ancestor of HEAD and to be what the push destination holds (#2432); `--pr N
  --check` judges the whole range and says how to narrow it. A live `create` confirms the
  destination branch directly through its credentialed push endpoint, excludes only that
  confirmed history, and pins the existing ref during its plain push. An absent branch
  keeps the whole range; unreadable or divergent state refuses. `create --check` judges
  the whole range and explicitly reports that it cannot confirm the remote head.
  `deskevidence flip` offers a snapshot of `refs/remotes/origin/<branch>` for the branch it
  commits on, as an offline estimate only: it pushes nothing, and `deskpr` re-judges the range
  against live state when the branch is published. A snapshot that yields no tip still names
  why, and a widened refusal never offers to amend a commit the remote may already hold. The
  conditional-write Evidence landing offers no tip (it judges its admitted source against
  `main`, and pushes no source commit). Every caller's tip choice is pinned
  by `TestPubIdentityCallersTip`; the fail-first evidence is
  `internal/deskkit/publishidentity-mutations.json`.
- **`deskevidence` commits as the verifier App via the Contents API**, so its own landing is
  correctly attributed — this gate is the defence-in-depth layer over the verifier worktree it
  derives witness attribution *from*. In the sanctioned post-merge verify flow that worktree
  sits at the target branch, so the range is empty and the gate is a clean no-op.

### The logged scan override (`--force-scan-override`)

`deskpr create`, `deskpr update`, `deskpr edit`, `deskreply`, `deskdigest --post` and
`deskdisposition set` accept `--force-scan-override "<why>"`, which proceeds past a **secret-scan refusal** and writes
an audit row naming the tool, the verb, the surface digest, the stated reason and the
identity that stated it. The reason is required and must be long enough to be one.
`deskdigest --post` is narrower: its flag covers the personal-data and self-containment
refusals only. The digest body is first scanned for credentials and ruling claims, and that
scan has no override; the source text must be fixed.

`git push` takes no flag of ours, so the `deskpushguard` pre-push hook takes the same
audited override from its environment instead: `DESKPUSHGUARD_SCAN_OVERRIDE="<why>"`. A
refusal names the form of the caller that hit it: a pre-push refusal names the variable, a
`deskpr`/`deskreply`/`deskfile` refusal names the flag. `deskpr` hands its own flag's
reason to the hook on the push it makes, and clears any ambient value when it has none, so
an ambient variable never overrides a `deskpr` push. A refusal that is not overridable (a
withheld identifier, a ruling claim) advertises neither form.

**Policy is unchanged: exit 5 without the flag is a STOP**, and it is still never a
fallback trigger. The flag exists because a hard block with no override had only two
outcomes once the scan was wrong, and the house paid for both: the PR stranded for days
(#775 — a fix left unpushed in two abandoned worktrees, because rewriting the flagged text
would have desynced a recorded Evidence row from what was actually run), or the worker left
the sanctioned transport for raw `git push` (#585), discarding every other guarantee the
wrapper provides and leaving no record that a scan was skipped. The override replaces an
INVISIBLE bypass with an AUDITED one; it does not soften the refusal. Refusal messages
advertise it, because #585's worker was told "no override flag by design".

Not everything is overridable: the impersonation guard (a body written in a configured
human's voice) is not, since "the operator asserts it is fine" is the assertion that guard
exists to disbelieve, and rewording is always available there.

Reviewing bypasses is one command:

```bash
grep scan_override ~/.config/assay/audit.jsonl
```

The scan's accuracy in both directions, the acceptance run behind these verbs, and the
proof each refusal can fail, are the ship bar in `docs/desk-tools-gate-bar.md`.

### The house callout — a deployment's own outbound rule (desktools-v2/11)

The outbound-write check (desktools-v2/10) is a compiled table. A deployment that has a rule
the table cannot know (a list of words, a naming scheme, an internal classifier) names ONE
executable of its own, and the check consults it on every outward write the compiled layer
passed — including one with no text, which it receives with an empty `fields` list. A push is
put to it once for the branch name, once per commit message and once for the added lines, so
a push of N commits is N+2 consults. The callout can only **narrow**: the compiled layer runs first, and only a write it passed is
put to the callout. A callout cannot clear a compiled refusal, and for a write the compiled
layer refused it is never executed.

Three roster keys, all optional (`~/.config/assay/roster.env`):

| Key | Meaning |
|---|---|
| `ASSAY_OUTBOUND_CALLOUT` | Absolute path of the executable. Unset means compiled checks alone. |
| `ASSAY_OUTBOUND_CALLOUT_REQUIRED` | `public`: a write to a public or unknown target with no callout configured is refused. Private targets are unaffected. Also read from the environment: set it there as well, because a roster that fails validation loses its own copy and the environment copy is what keeps the requirement. |
| `ASSAY_OUTBOUND_CALLOUT_TIMEOUT` | Go duration, 1s to 60s, default 5s. |

A key that is SET but malformed (relative path, a list, a timeout outside the range, a
`REQUIRED` value other than `public`) is not "unconfigured": the roster still loads and every
outward write is refused, naming the key. The startup configuration echo prints the path, the
required mode and the timeout, and marks the path `INVALID` whenever any of the three keys is
malformed — a valid path beside a bad timeout still refuses every write.

**The contract.** The executable is run directly, with no shell. It must be an absolute
path to a regular, executable file that is not group- or world-writable, in a directory that
is not either. Its environment is exactly `PATH`, `HOME`, `TMPDIR` and `LANG`: it never
holds the caller's token or any `ASSAY_*` variable. Those four carry the **calling process's
own values** (one that is unset there is left out), so whoever runs the desk verb chooses
them. A callout must not let them decide anything. It sets its own `PATH` or names its tools
by absolute path, or a missing or substituted tool decides for it; and it sets its own locale
(`LC_ALL=C`, exported), or a caller's `LANG` naming a multibyte locale in which the write's
UTF-8 bytes are not all characters makes a text tool skip that field without an error. The
example below does both.
It receives ONE JSON object on stdin:

```json
{"version":1,"verb":"deskfile new","role":"worker","repo":"example-org/example-k8s",
 "visibility":"public","kind":"issue",
 "fields":[{"name":"title","text":"..."},{"name":"body","text":"..."}]}
```

`visibility` is `public`, `private` or `unknown` (a target the roster does not list is
`unknown`, never `private`; a target listed `:internal` is sent as `public`, the exposure
class it is gated under, so no other value ever arrives). `kind` is `issue`, `change`, `comment`, `review`, `label`, `file`,
`commit` or `ref`. A field with no text is not sent. The object is one line.

Each `text` is a JSON string, and the callout must **decode** it before matching anything
against it. `&`, `<` and `>` arrive as themselves (no HTML escaping), but a line break arrives
as `\n`, a tab as `\t`, a quote as `\"`, a backslash as `\\`, and other control characters
and U+2028/U+2029 as `\uXXXX`. A callout that greps the raw JSON misses a listed word that
contains `"` or `\`, and a listed phrase that a line break splits in the write.

On stdout it prints, as its first word, exactly `allow` or `block` (lower case; the first word
ends at any whitespace, a line break included); anything after `block` is the reason, and
anything after `allow` is ignored, so a wrapper that prints a child's answer and then its own
text is read by the child's first word. Exit status must be 0.

Everything else is a refusal, and the message says which failure it was: the file is missing
or unreadable, or group/world-writable; a non-zero exit; no answer within the timeout; empty
output; more than 64 KiB of output; a first word that is neither `allow` nor `block`. For those,
the refusal says WHICH failure in generic words; what the callout printed is shown on stderr
only, as below.

The refusal is `house.callout`, exit 5, and `--force-scan-override` does not apply to it.
Everything the callout printed — its reason, an off-vocabulary answer, its own stderr — is
printed to **stderr only**, on one line each, control characters removed. It is deliberately not
in the returned error, the audit log or anything sent to the forge, because verbs log their
errors and the reason can quote the text it matched. The audit log gets one
`outbound_callout` row: the rule id, the outcome, the kind and a digest, never the text.
When the callout answers `allow`, anything it wrote to its own stderr is still printed to
stderr, the same one line, so a diagnostic beside an `allow` is never silent.

An example executable (invented word list; the shipped test fixture is
`tools/desk/internal/deskkit/testdata/outbound-callout/example-sweep.sh`):

```sh
#!/bin/sh
# EXAMPLE house callout (invented values): block any write whose "text" fields contain a word
# or phrase listed in a file the deployment owns. Reads the request on stdin; prints `allow`
# or `block <reason>`. List: one word or phrase per line, one space between a phrase's
# words, no blank lines, LF line endings; matched case-insensitively as fixed strings.
# It answers `allow` ONLY when every step below ran and the match reported "no match": a tool
# that is missing, fails or is killed is a block, as an unreadable list is.
# Its own tools and its own locale, never the caller's: the PATH and LANG values it is handed
# are the calling process's. In a locale where the write's bytes are not all characters, the
# extraction below would leave a field out with no error; in C every byte matches as itself.
PATH=/usr/bin:/bin
LC_ALL=C
export PATH LC_ALL
words=/etc/example-house/withheld-words.txt
# A blank line would match every write and a CRLF ending would match none: refuse either.
grep -q -e "$(printf '\r')" -e '^$' "$words"
case $? in
  1) ;;
  0) echo "block the word list has a blank line or a CRLF line ending"; exit 0 ;;
  *) echo "block the word list is unreadable"; exit 0 ;;   # fail closed: no list, no verdict
esac
# Each "text" value is a JSON string: decode it before matching. `\\` is held aside first so
# an escaped backslash followed by n is not read as a line break; every whitespace escape and
# \uXXXX (control and line-separator characters) becomes a space; any other escape (`\"`,
# `\/`) is the character itself; runs of spaces fold to one, so a listed phrase matches
# across a line break, a tab or a run of spaces in the write. Each step's own exit status is
# checked: a pipeline reports only its last command's.
texts=$(grep -oE '"text":"([^"\\]|\\.)*"')
case $? in 0 | 1) ;; *) echo "block the text could not be extracted"; exit 0 ;; esac
hold=$(printf '\001')
decoded=$(printf '%s\n' "$texts" |
  sed -e 's/^"text":"//' -e 's/"$//' \
      -e 's/\\\\/'"$hold"'/g' \
      -e 's/\\u[0-9A-Fa-f]\{4\}/ /g' -e 's/\\[bfnrt]/ /g' -e 's/\\\(.\)/\1/g' \
      -e 's/'"$hold"'/\\/g' -e 's/  */ /g') || { echo "block the text could not be decoded"; exit 0; }
printf '%s\n' "$decoded" | grep -qiF -f "$words"
case $? in
  0) echo "block the write names a word on the house list" ;;
  1) echo allow ;;
  *) echo "block the word match did not run" ;;
esac
```

Install it, then set it:

```bash
install -m 0755 example-sweep.sh /opt/example-house/outbound-callout
echo 'ASSAY_OUTBOUND_CALLOUT=/opt/example-house/outbound-callout' >> ~/.config/assay/roster.env
echo 'ASSAY_OUTBOUND_CALLOUT_REQUIRED=public' >> ~/.config/assay/roster.env
echo 'export ASSAY_OUTBOUND_CALLOUT_REQUIRED=public' >> ~/.profile
```

The roster copy of `REQUIRED` is lost with the rest of a roster that fails validation; the
environment copy is not. Set it in the environment every desk verb runs in (a login profile
here, the container spec in a pod), not in the roster alone.

The example is an example. It reads its tools from `/usr/bin` and `/bin` only: where yours
live elsewhere, change its `PATH` line, or every write is refused because the match cannot
run. It folds ASCII whitespace only, so a listed phrase whose words a no-break space separates
in the write is not matched. And it refuses every write while its list has a blank line or
CRLF line endings, rather than matching everything or nothing. It matches in the `C` locale,
so case is folded for ASCII letters only: a non-ASCII letter in a listed word matches only
in the case the list spells it. An empty list (a file of zero bytes) names
nothing, so every write is allowed.

The shipped fixture is this script with its list beside it, and a test holds the two
identical and drives the fixture through the real request encoding with listed words that
contain `&`, `<`, `>`, `"` and `\`, and a phrase split by a line break, a CRLF and a tab.
Further tests drive it with the caller's `PATH` emptied or led by a substitute `grep` (the
listed word is still refused), and with each of its tools missing or failing (every write is
refused, never let through).

One callout round trip is a process start (a few milliseconds for a shell script) on top of
whatever the executable does, per consult — a push pays it N+2 times; the timeout bounds the
worst case of each.

### Desk-decided: the merge is the gate (attention-budget/19)

The driver holds merge on every pull request, so a desk that takes a REVERSIBLE default
does not need a ruling first — the `default-forward-reversibility` guardrail already says
so. What it needs is for the pull request to SAY, at merge time, that this is a choice the
desk made rather than one the driver already ruled on. A one-line design patch put to the
driver as a bare "do it / drop it" is the shape this closes: a draft PR that states what
was chosen, what the alternative was, and what it costs to reverse would have been the
whole conversation.

**One term, one label, one marker.** The term is **desk-decided** — the counterpart of the
existing `human-decided` label (which records a HUMAN act and is refused for every role;
this one records a DESK act and is applied directly through `deskkit.LabelChange`, the
same create-if-missing path `deskflip`'s queue-label swap and `deskpost`'s verdict labels
already use). The machine marker is the existing `<!-- desk-r3-decision v1 -->` comment —
the same one the weekly decision digest already reads on issue comments — reused verbatim
on PR bodies rather than inventing a second word.

**The block.** `deskpr create --decided <file>` / `deskpr edit --decided <file>` takes a
file of numbered items, each carrying exactly three fields:

```
1. decision: <what the desk chose>
   alternative: <the option not taken — a real one, or "none workable — <why>">
   cost: <what reversing it costs the driver: "decline this PR", "one revert", or the
     concrete cost>
```

The tool writes it into the PR body under the fixed `## Desk-decided` heading, with the
marker on its own line, and applies the `desk-decided` label alongside it. `create`
REFUSES (exit 5) an empty file, an item missing a field, or a body that already carries a
**hand-written** `## Desk-decided` heading (a brand-new PR has no prior block of its own to
replace — remove the hand-written one and use `--decided` instead). `edit` does not refuse
on that shape: its replacement body is routinely a copy of the PR's own current body, so a
prior `--decided` block already present is **replaced in place**, not duplicated. If the
label write fails after the body has already landed, the tool reports that failure AS
ITSELF (a non-zero exit naming the PR URL) rather than rolling it into, or masking it
behind, the create/edit's own result — the block is the record, the label is only the
at-a-glance view. On `edit` the re-review notice is posted BEFORE the label write, so a
label failure never swallows it. The remedy is `deskpr edit --decided` with the PR's
current body: an unchanged body is otherwise a no-op, but when `--decided` is given and the
label is missing it applies the label (and nothing else — no body write, no notice).

A PR that only carries out rulings already recorded elsewhere declares nothing: it passes
no `--decided` and gets neither the label nor the block. The tool cannot tell "this needed
no declaration" from "this should have declared one" by itself — that is the reviewer's
call (below).

**The ready-flip gate — mechanical about a FOUND decision, not about silence.**
`deskflip`'s `desk-decided` condition (evaluated right after `checks-green`) is mechanical
on two points: a `## Desk-decided` block, when present, must PARSE, and the `desk-decided`
label and the block must AGREE — a label with no block, or a block with no label, refuses.
What is NOT mechanical is whether a PR that declares nothing in fact took an undeclared
desk decision; that is the reviewer's question, and the reviewer kit (`cmd/deskdispatch/
references/review-prompt.md` §15) asks it on every review. A reviewer who judges that the
diff took an undeclared reversible default names it in the verdict with the fixed line
`Undeclared-desk-decision: <one line>`, and the flip refuses while that line stands at the
CURRENT head (a value of `none`, `none found`, `none observed` or `none identified`, any case,
optionally followed by a separator and an explanation, records a clean check and holds
nothing; an empty value holds) — cleared by `deskpr edit --body-file <the PR's current body> --decided F`
and a fresh DECISIVE verdict (APPROVE or REQUEST_CHANGES) at the same head, in the same
lane, that omits the line; no new commit required. The two review lanes are read separately, because the correctness and security
verdicts are posted by the same reviewer App in parallel: a `Security-Review:` verdict never
clears a correctness-lane finding (nor the reverse), and a COMMENTED note that is not a
verdict clears nothing — so the answer never depends on which lane posted last. The
head-stable re-gate re-runs this condition against its fresh read of the reviews, body and
labels, so a finding posted during the checks is still seen. `deskpost ready`, the other
verb that performs the same ready-flip, runs the SAME condition — one shared implementation,
`deskkit.DeskDecidedRefusal` — on its first read and again on its pre-mutation re-read, so a
PR `deskflip` refuses here cannot be flipped through `deskpost ready` instead (#1694).
**Absence of a block, by itself, is NEVER a refusal** — that is the stricter alternative (option 2 of the driver's
decision on #1677) and is not built without a ruling naming it specifically.

**Holding a change until another merges.** A line of its own in the PR description,

```
Hold-until: #<number>
```

keeps the change in draft, and unmerged, until that pull request of the same repository has
merged (#8391). `deskflip` (condition `hold-until`), `deskpost ready` and `deskautolane merge`
run one shared gate, `deskkit.HoldUntilGate`, and run it again on their pre-mutation re-read.
`deskboard` shows the same reason as a BLOCKED row, so it recommends neither a flip nor a
merge. The lift is read from the forge: the named pull request must report merged (closed
without merging does not count). Removing the line from the description is the only manual
lift. A named pull request that is not merged or cannot be read is could-not-check (exit 6).
A hold line that cannot be read refuses (exit 5): no colon, no `#<number>`, another
repository, or trailing text. Several lines all hold. A line inside a code fence holds too,
so quote the syntax in running text, not at the start of a line.

A `## Desk-decided` heading inside a fenced code block is a quoted example, not a
declaration: the section reader skips fenced regions, so a PR body that documents the
format neither trips `create`'s hand-written-heading refusal nor `deskflip`'s label/block
check.

The reviewer kit also asks the converse question: a DECLARED item that falls inside the
`default-forward-reversibility` guardrail's fixed human-gated set (merge, weakening a
security control, identity/auth, money movement, durable-data deletion, anything leaving the
repo) is itself a blocking finding — the label and block grant nothing, so a mislabelled
one-way call is caught there or nowhere.

**Interim practice, retired by this feature.** Before `--decided` existed, a desk-taken
default was declared in one PR comment opening with the literal line `**Desk-decided**`
followed by the same numbered decision/alternative/cost list — searchable
(`in:comments "Desk-decided"`) but neither a label nor a body section, so it never showed
in a PR listing. That comment form is retired now that the tool exists; a PR should carry
the `## Desk-decided` body section and label instead.

## deskboard health — default-branch health (#295)

A PR's own green check says the PR is fine **in isolation**; it says nothing about the
branch it merges into. Before this verb the board could not tell "main is healthy" from
"main's health was never checked", so the desk reviewed, approved, flipped and merged PR
`example-org/example-k8s#9` onto a `main` that had been red for 29 minutes.

```bash
deskboard health            # JSON (loops consume this)
deskboard health --table    # human table, alarms first
```

The same probe rides on `deskboard actions`: its header carries `mainHealth`, the
`MAIN-RED` / `MAIN-UNKNOWN` lines print **above** every row (a red `main` outranks a
merge onto it), and each row on an affected repo is flagged `baseBranchRed` with a note.
An **absent** `mainHealth` field means the verb did not probe — never that it found
nothing wrong. `review-queue`, `prs`, `queue`, `awaiting`, `nextup`, `dispatch`, `todo`, `next`,
`next-up`, `throughput`, `scope`, `policydrift`, `stalled`, `milestones`,
`orders`, `change`, `reviews`, `diff` and `files` do not probe. That list is not prose upkeep: `TestNonProbingVerbs_OmitMainHealth` asserts
the absence for every verb on it (JSON **and** `--table`), `TestVerbInventory_Complete`
fails if a verb is added without being classified, and `TestREADME_NamesEveryNonProbingVerb`
fails if this sentence drifts from the guard.

**Three states, never two** (`docs/three-state-instrument-rule.md`):

| State | Meaning |
|-------|---------|
| `green` / `red` / `pending` | checked, with the commit the verdict was taken at. `green` = "green at that commit, for the jobs that ran there" — there is no per-repo expected-check list, so a path-filtered job set that passed reads green (the tracked `expected-checks per repo` gap, `docs/three-state-instrument-rule.md` → `follow-up: #33`) |
| `no-ci` / `no-commits` | nothing to assess, and it says which — not "green" |
| `unknown` | **could-not-check**: read failed, page cap hit, or a CI-running repo had no check runs anywhere in the lookback window |

**Noise budget.** A signal that fires constantly gets ignored, so: a `cancelled` run is
not red (on a default branch it is nearly always a concurrency supersede); a head commit
with no check runs is not an alarm but a reason to walk back up to 5 commits to the last
commit CI actually ran on (reported as `behindHead`); and only red/unknown print a line
each — everything else collapses into one always-printed summary that names the repo set
covered, so silence can never be mistaken for health.

**Read cost.** The probe is 2 `gh api` GETs per watched repo on the common path (one
`commits?`, one `check-runs`), worst case 1 + 5 when every commit in the lookback window
is check-less. `actions` is the desk's hot path, so this is the budget to watch as the
watched-repo set grows. These GETs ride the conditional-request cache below: an unchanged
`main` answers 304 and is not charged.

**It annotates; it does not block.** deskpost owns the ready-flip gate. Whether a red
`main` should hard-block a flip on that repo is the open human call on #295.

## deskboard read cost — conditional reads, the per-PR skip, and the refuse-floor (#2421)

An App installation's REST quota is 5000 calls an hour and a watcher sweeps `actions`
every few minutes. Before #2421 every sweep re-read every open PR in full, so the
per-sweep cost grew with the open-PR count (measured on a fake forge: 15 charged calls at
5 PRs, 105 at 50, on EVERY sweep of an unchanged board) and a busy board exhausted the
quota. Now a repeat sweep of an unchanged board costs a constant handful of charged calls
for PRs by trusted authors (the same fake forge, all PRs by one trusted author: 1 charged
call at 5 PRs and at 50). Each open PR by an untrusted author still costs one uncached
GraphQL trust-blessing read per sweep, so that part of the cost grows with the number of
such PRs.

**Conditional reads (every deskboard verb).** deskboard — and only deskboard; no other
tool's transport changes — installs a transport on the resolved GitHub backend. A GET whose
last `200` carried an `ETag` or `Last-Modified` is re-sent with `If-None-Match` /
`If-Modified-Since`; on a `304` (which GitHub does not charge against the core quota) the
cached body is served as the `200` it was. A cached body is served ONLY after the forge
itself answered `304` for that exact validator — there is no time-to-live, so a cached
"approved" or "green" can never be served without the forge confirming it is current.
The cache lives under the desk-tools state dir at `<state dir>/deskboard-cache/`
(`http/` for response entries, `prfacts/` for the per-PR skip); entries unused for 7 days
are pruned after a successful `actions` sweep. A missing, unreadable, corrupt or
mismatched entry is a miss — the read goes out unconditionally. Writes are temp-file +
rename, so concurrent deskboard runs never read a torn entry. Bodies over 4 MiB pass
through uncached. GraphQL (POST) reads are never cached. The GitLab backend is unchanged.

**Per-PR skip (`actions`).** The changed-file set and the reviewed-sha→head file interval
are reused from the previous sweep only when the PR's head sha, `updatedAt`, base branch
AND a digest of its check rollup all match; the review set and the check rollup themselves
are always fresh from the sweep's one repo-level snapshot. A backend that reports no
`updatedAt` never skips. Only complete, error-free reads are remembered. The trust-gate
blessing read for an untrusted author is never skipped. When unsure, it re-reads.

**Cost report (`actions`).** The JSON header carries `cost` — `requests`, `charged`,
`notModified`, `skipped`, `byClass` (requests and 304s per endpoint class), `rateLimit`
(lowest `X-RateLimit-Remaining` seen per resource, with its limit and reset time) and the
`floor` in force — and stderr gets exactly one line:

```
deskboard: cost requests=5 charged=1 notModified=4 skipped=10 byClass[requests/304]=... core.remaining=4890 reset=... floor=500
```

**Refuse-floor (`actions`).** When a response during the sweep reports the core or graphql
quota below the floor, the sweep stops sending, prints no board, and exits **4**
(rate-limited) with a message naming the reset time. A sweep that stopped part-way never
prints: a board missing the PRs it could not read would look complete, and a could-not-read
is never an empty board.

```sh
deskboard actions                       # floor 500 (10% of the hourly App quota)
deskboard actions --rate-floor 1000     # flag wins over the env var
DESKBOARD_RATE_FLOOR=200 deskboard actions
deskboard actions --rate-floor 0        # disable the floor
```

A malformed floor (flag or env) refuses with exit 5 before any read.

## deskboard zero-CI disambiguation (#1652)

A `0✓ 0pend 0fail` CI cell used to cover two opposite facts — "checks never ran" and
"no checks are configured for this diff" — and the flip signal read both as green:
`#332` sat on the board with zero runs (CI genuinely never fired) and was
indistinguishable from `examples#24`, whose zero was legitimate path filtering. On a
board whose top line is MERGE-NOW that is the three-state rule
(`docs/three-state-instrument-rule.md`) violated in the dangerous direction: absence of
evidence rendered as evidence.

Every row whose rollup counts zero checks now goes through the **zero-CI probe**
(`cmd/deskboard/zeroci.go`), on `prs` and `actions` alike, and the cell names WHICH
zero it is:

| `ciZero` | Meaning | Green? |
|----------|---------|--------|
| `no-checks` | verified: no check runs and no commit statuses at head, AND no workflow at head would fire on this diff (no workflows, or branch/path filters exclude it) | vacuous green ONLY on repos with no PR CI (deskkit policy); the MERGE-NOW note annotates it as a CHECKED zero |
| `checks-never-ran` | verified: nothing ran AND ≥1 workflow at head WOULD fire on this diff — the PR is **UNVALIDATED** | never green, on any repo; the row classifies **CI-NEVER-RAN** (retrigger/investigate CI, never a flip) |
| `unverified` | **could-not-check**: a read failed, a list truncated, a workflow had a shape the parser does not model, check runs/statuses exist that the rollup counted as zero, or every run was SKIPPED/NEUTRAL (no verdict produced) | never green; the row classifies **CHECK** |

The JSON rows carry `ciZero` + `ciZeroDetail` (absent when the rollup counted at
least one check — absence never means green), and the `actions` audit line tallies the
never-ran/unverified rows so a later reader can see the probe ran.

Two flip-side rules follow directly: "CI green" requires at least one completed
successful check, not the absence of a failure (ask 2); and a distinction the probe
cannot compute is SAID on the line — `0 checks (unverified)` — never smoothed into a
bare zero (ask 3). The probe reads check runs + the combined commit status at the
head sha, the `.github/workflows` listing and each workflow's triggers at the head sha
(hand-rolled parser, dependency-free, **fail-closed**: any unmodelled shape is
`unverified`, never a guessed `no-checks`), and — only when a workflow carries a path
filter — the PR's changed files. It never errors the board: a failed probe degrades
its one row to `unverified`, the same contract as branch health. deskpost's ready
gate is unchanged (a `ciEmpty` on a CI-required repo is still exit 6 there); making
the gate consume the same distinction is the natural follow-up, not this PR.

## deskboard milestones — milestone state from stream-view documents

`deskboard milestones <stream-view.json>... ` renders the milestone section of one or
more `stream-view/v2` documents (`-` reads one from stdin). It is a pure, in-process
consumer of the versioned projection (`docs/stream-view-contract.md`): it decodes with
`statusgen/streamview`, fetches nothing and writes nothing.

- It shows what the wire says and derives nothing. Supported scope, work remaining,
  acceptance, availability, prerequisites, holds and evidence are separate facts; zero
  work remaining prints as `0 remaining` beside the acceptance state and is never
  summarized as done.
- Source coverage and every listed unknown print first. A `stream-view/v1` document is
  shown as `not-assessed` (it predates milestones), never as "no milestones".
- A document whose contract version this build cannot decode, or that fails
  validation, is **refused** (exit 5) naming the file; nothing is partly rendered.
- Legacy aliases collapse onto the canonical milestone: no extra row, no change to
  approval state; a disagreement between views is printed as `CONFLICT`.
- Untrusted text is printed quoted (control characters and escape sequences are inert).
  Views from, and evidence or source locators naming, a repository outside the board's
  allow-list are `[withheld]` and counted.

### One milestone report: text or a self-contained page

`deskboard milestones [--table | --html] <milestone-report.json>` renders one
`milestone-report/v1` document written by `statusgen milestone-report`
(`docs/stream-view-contract.md`, "Milestone report"). It accepts exactly one report and does not
mix it with stream views.

- `--html` writes one page with inline styles, no script and no external request. Pair it with
  `--out` and a file in the directory `deskboard scratch` returns, so it lands outside
  repositories. `--html` with `--table`, `--json`, `--quiet` or a stream view is refused (exit 5).
- The six counts use one panel each on a shared scale. An unknown reading is a marked gap in the
  line and `unknown` in the table, never zero.
- Zero remaining briefs with acceptance outstanding says so in words. A path that rests on a
  missing reading is labelled `PROVISIONAL` with its reasons.
- The counts cover the milestone and its prerequisite milestones, each brief once. When the
  latest complete history reading and the current records disagree on remaining work, both
  numbers stay and a notice names the difference. Withdrawn briefs are left out of both. A document
  that fails the contract's consistency checks is refused.
- A report about a repository outside the allow-list is refused without naming it; evidence and
  source locators for such a repository are withheld and counted. When an invalid report names one,
  the refusal withholds its detail.
- Text from the document is quoted on the terminal, and the page carries no control characters. A
  dependency drawing of more than 400 nodes is left out; the lists still name every node.

## deskboard stalled — the stalled-draft detector

A PR whose owning brief is `withdrawn` receives advisory disposition `reconcile`,
before the behind-main close-candidate heuristic. Inspect surviving code, evidence
and current claims before retargeting it or proposing closure through the ordinary
independent confirmation gates. Retirement alone is neither completed work nor a
stopped worker. Use `statusgen withdrawal-audit` against a candidate board to find
these overlaps before rollout, including PRs that are fresh and thus not stalled.

The review loop assumes a persistent worker: the reviewer requests changes, the worker
fixes and replies. Sessions die, so sometimes nobody replies — and nothing noticed. The
measurement that motivated this verb: **all 80 open PRs across at+tracker were drafts, 74 of
them sitting at CHANGES_REQUESTED with no responder.** `stalled` turns that silent state
into a routed event.

```bash
deskboard stalled                       # human table (the default — this is a scan verb)
deskboard stalled --json                # the dispatch shape loops consume
deskboard stalled --min-age-hours 24    # tighten/loosen the stall window (default 48)
```

Note the inverted default: every other deskboard verb emits JSON and takes `--table`;
`stalled` is a discovery verb read by a human or a desk, so it prints the table and takes
`--json`. Both carry the STALE/audit banners; passing `--table` **and** `--json` is a
refusal (exit 5) rather than a silent pick, as is a `--min-age-hours` this tool cannot
parse — a board run with the operator's window quietly swapped for the default is a board
they did not ask for.

**A PR is stalled when ALL of these hold**, and the row names the evidence for each:

| Condition | Signal read |
|-----------|-------------|
| open | `state` from the PR list — MERGED/CLOSED never appear (#247) |
| draft | `isDraft` |
| blocked at head | the reviewer App's latest decisive review, reduced by `deskkit.ReduceAppVerdict` |
| no push in the window | the head commit's **committer** date, when the commit is the **author's** |
| no author reply in the window | the latest PR conversation comment **by the PR author** |

Both clocks must be past the window. An author who pushed OR replied is working, not
stalled — and a comment by anyone else (a reviewer nagging an abandoned PR) does not
reset it.

**Both clocks are author-scoped, and that needs the two renderings of one identity.**
GitHub names the same App differently depending on the endpoint: `gh pr list --json
author` gives `app/<slug>`, while every REST payload (comments, reviews, commits) gives
`<slug>[bot]`. Comparing the two as plain strings answers "different actor" for **every**
App — and the fleet is largely App-authored, so the responder clock would be dead on
nearly every PR this verb exists to triage, while `lastAuthorCommentAt` reported "the
author never replied" as established fact. The fold lives once, in `deskkit.SameActor`.

The push clock counts only a push **attributable to the author**. `prsync --push` merges
`origin/main` and pushes, and the desk's loop tells workers to merge main on conflict; if
any such push reset the clock, a draft abandoned months ago would read as freshly pushed
forever. The row carries `lastPushBy` and `pushIsAuthors` so a recent `lastPushAt` on a
stalled row is legible rather than contradictory. A commit GitHub attributes to **no**
account is UNKNOWN, not foreign — it stays on the author's clock, because inventing a
stall from missing data is the same defect in the opposite direction. When nothing at all
is attributable to the author, the stall is measured from the decisive review — the
moment the ball entered their court.

**The canonical reduction, and its first consumer**
([#268](https://github.com/medici-finance/assay/issues/268)). `stalled` consumes
`deskkit.PRState` — head SHA, draft, open/merged/closed, the reduced App verdict, the CI
verdict — rather than re-deriving PR state locally. `PRUnknown` is the zero value of the
state kind on purpose: **"not stated" must never read as "open"**, which is the shape
[#247](https://github.com/medici-finance/assay/issues/247) named. Note what this
does **not** yet claim: `board.go`'s `reduceReviews` is still live and untouched (it
carries security-marker and approved-age concerns `deskkit` does not), so two reducers
exist today and migrating the older one remains outstanding against #268.

**Unassessable is a row, not a silence** ([#236](https://github.com/medici-finance/assay/issues/236)).
If a PR's verdict, push date, or comments cannot be read, that PR is reported as an
`unassessable` row naming **which** signal failed — it is never dropped, and never
resolved to stalled or clean. The rest of the board still renders and the run exits 0:
partial data is labelled, not fabricated. The granularity boundary is deliberate — a
whole-repo PR-list failure is **fatal** (exit 6), because "no stalled drafts in that
repo" would be a claim nothing verified.

The same rule applies to the enumeration's own limits: a repo with **more** open PRs than
one read takes is named in a `truncated` array (and a `TRUNCATED` line in
the table), because some of its open PRs were never examined. The stderr WARN that
already existed is invisible to a loop consuming `--json` — the array is empty, never
absent, so "we enumerated everything" is a positive statement.

**Disposition is advisory.** `shepherd` is the default; `close-candidate` requires
positive evidence — the branch is more than 200 commits behind main, or its owning brief
is `done`/`superseded`. A withdrawn owner takes precedence and reports `reconcile`,
including when the behind-main threshold is exceeded. A signal that could not be read never produces a
`close-candidate` (an unreadable compare reports `behindMain: -1`, not `0`). PR ownership
is invisible: the desk or the human decides whether to adopt, and no loop auto-adopts.

Cron/loop wiring is not this verb's business — desks call `deskboard stalled --json` from
their existing loops.

## deskboard actions — HUMAN-GATE, CI-UNKNOWN, and honest tombstones

**`HUMAN-GATE` (#241).** The classifier read any App `APPROVED` at head plus green CI as
flip-and-merge-eligible, braked only by the risk-path/security pair. "Risk-classed" is a
*security-surface* list; **human-gate is a different set** — integrity-check logic,
irreversible operations, statusgen gate semantics — so `#223` (`[HUMAN GATE]` in its
title) was ranked **first** on the board as *"desk flips, then merge now"*. A declaration
the board can read now produces a terminal `HUMAN-GATE` action instead, and the row is
excluded from the MERGE-NOW count and decay banner. Any ONE of these declares it:

| Form | Example |
|---|---|
| label | `human-gate` (also `gate: human`; case-insensitive) |
| title | `[HUMAN GATE] …` / `[human-gate] …` |
| body line | `Gate: human` (mirrors the owning brief's key) |

Prose does **not** count — a gate that describes intent rather than asserting a
machine-checkable property is the defect #223 exists to close. Note the deliberate
narrowing versus the issue's suggested fix: a human gate bars the **merge** and the
done-flip, **not** the desk's ready-flip, so the note says both halves — *the desk may
flip it ready, then STOP; the merge is the human's*. The deskpost half of #241 (`ready`
refusing the flip on the same declaration) is **not** in this change and #241 stays open
for it.

**`CI-UNKNOWN` and the StatusContext blind spot (#268, divergence 3).** The rollup is a
union: `CheckRun` nodes carry `status`+`conclusion`, `StatusContext` nodes (legacy commit
statuses) carry `state` and no status. Only the first half was decoded, so every
StatusContext fell through `status != "COMPLETED"` and counted as **pending forever** —
a repo on commit statuses could never leave `WAIT-CI` while deskpost's REST reducer
called the same head green. Both shapes now decode, and a fourth counter (`ciUnknown`)
holds entries neither shape explains: it blocks the approve+green path rather than being
absorbed into `pending` (never clears) or `pass` (fail-open). The `?unk` term prints only
when there is something to report.

**Security-marker divergence (#268, divergence 2).** deskpost accepts
`(?i)^[ \t]*Security-Review:[ \t]*pass[ \t\r]*$`; this board requires the trimmed line to
be exactly `Security-Review: pass`. So `security-review: pass` flips via deskpost while
the board reports SECURITY-REVIEW-REQUIRED forever and the desk re-dispatches a review
deskpost considers done. The board does **not** widen its accepted set (its set is a
strict subset — the safe side); it now *reports* the disagreement, naming the offending
line and the canonical form. The structural fix (one PR-state snapshot in `deskkit` that
both tools render) is #268's own ask and is not done here.

**`CI-UNVERIFIED` — an empty rollup is not a green one (#400).** `CI-UNKNOWN` covered the
rollup entry the board *could not read*. It did not cover the rollup that carries **no
entry at all**: on a CI-required repo an empty or absent `statusCheckRollup` meant nothing
failed and nothing was pending, and the late `FLIP` arm — which never consulted `ciGreen`
— printed *"APPROVED at head, **CI green**, draft — desk flips ready"* over checks that
had never reported. `deskpost ready` refuses that identical state (`case ciEmpty` on a
CI-required repo → unverifiable, exit 6), so one tool exited 6 while the other recommended
the flip. The two now agree: **`CI-UNVERIFIED`**, naming the empty rollup. The same arm
also catches a rollup carrying only `SKIPPED`/`NEUTRAL` entries — no check reported a
verdict there either.

**`MERGE-STATE-UNKNOWN` — mergeability, read as four states (#400, #54).** `mergeConflict` was
`DIRTY || BLOCKED`, so **everything else** counted as mergeable — including `UNKNOWN`
(GitHub has not finished computing it) and `""` (the field could not be resolved), both of
which classified `MERGE-NOW`. `readMergeState` now maps the field to *mergeable /
blocked / could-not-check / behind*, and its **`default` arm is the load-bearing one**: `UNKNOWN`,
absent, and any value GitHub adds to the enum later all arrive as could-not-check. A draft
in that state still classifies `FLIP` (the ready-flip does not depend on mergeability, and
the note says so); a non-draft classifies `MERGE-STATE-UNKNOWN` and the merge
recommendation is withheld until the state is re-read.

**`MERGE-BEHIND` — the review-time/merge-time gap (#54).** `BEHIND` used to fold into the
same mergeable bucket as `CLEAN`. It isn't a could-not-check like `UNKNOWN` — it is GitHub
*measuring* that the base has moved since this head was last synced, which means the App's
`APPROVED` verdict verified the diff against a `main` that is no longer the merge target.
The retro that opened #54 found five near-misses in one evening where a stale-base merge
silently reverted already-landed work; none were caught by any gate, only by a human
diffing against merged `main` by hand. `readMergeState` now splits `BEHIND` into its own
verdict, and `classify` withholds `MERGE-NOW` on it exactly as it withholds it on
`MERGE-STATE-UNKNOWN`: a draft still classifies `FLIP` (draft-ness alone gates the
ready-flip), a non-draft classifies `MERGE-BEHIND`, and both notes say to sync with main and
get a fresh review before merging.

**`EXPECTED` is not a passing status (#400 T1).** The rollup is a union, and its legacy
half (`StatusContext`) carries GitHub's `StatusState`: `SUCCESS` / `PENDING` / `FAILURE` /
`ERROR` / **`EXPECTED`**. `EXPECTED` — *"Status is expected"*, i.e. a required context that
has been declared and has **not reported** — was mapped onto `pass` beside `SUCCESS`. One
such context, approved at head, non-draft, `CLEAN`, produced `pass=1 ciGreen=true
MERGE-NOW` with *"CI green"* in the note, off a check that had said nothing. It counts as
`pending`: a check still owed. The shape enumeration could not have caught this — it
enumerates rollup *shapes*, and this is a *value* — so `statusStateBuckets` now declares
the whole enum, and a parity check fails if `board.go`'s own list of the values that field
can hold grows past the table.

**The open-PR population states whether it is complete (#400 T2).** Every count the board
prints — `mergeNowCount`, `unreviewedCount`, the row set itself — rides on one read of the open
PRs. That read walks to the end of the list, up to 1000 PRs per repo
([#6041](https://github.com/medici-finance/assay/issues/6041)). A repo with more is cut, and that was
a **stderr warning and nothing else**: the machine consumer reads the JSON, where a truncated population was
indistinguishable from a complete one. Every verb that reads a PR list now carries
`prPopulation` in its header — `complete`, the `cap`, and `truncatedRepos` — and the table
path prints `POPULATION TRUNCATED` naming the repos, saying in words that the counts below
are a floor. Three states as everywhere else: the field is **absent** on verbs that read no
PR list (`queue`, `awaiting`, `scope`, `health`), which never means "complete". `headOfPR`
gets the same distinction: over a capped read it says the PR *may be past the cut*, instead
of asserting it is not open.

> Both were found by *enumerating* rather than by adding another case: `TestClassify_ActionInventory`
> drives every rollup shape × every `mergeStateStatus` × every review state through the real
> `buildClassifyInput`, and fails if any ACTION the classifier defines is produced by nothing
> — the positive control that stops an absence assertion passing vacuously. It is what proved
> that **every `FLIP` the board had ever printed came from a row whose CI was never
> established**. `TestDispatch_VerbInventory` does the same for the verb set (parsed from the
> dispatcher, not hand-listed), and `TestReadme_VerbParity` for the verb list in this file.

**Tombstones say how a PR left (#247).** The `#209` lane labelled every vanished PR
`MERGED — drop from your list`, inferred from absence. Absence proves it left the open
set, not which way: `tracker#1580` was closed **unmerged** and was printed as MERGED, then
relayed to a human as fact — and the intake-desk's close-on-fix-landed lane makes an
irreversible write off exactly this bit. Each tombstone now reads the PR and reports
`merged` / `closed` (unmerged) / `open` (reopened) / `unknown`, with the `merged` boolean
**omitted** in the unknown case so a consumer cannot read a zero value as an answer.

## deskboard awaiting — the cross-repo AWAITING-VERIFICATION board

> **Renamed from `nextup` (#321).** `nextup` still works as an alias, and every report
> now states its population in-band. Measured on the live board: it returned 21 rows —
> 20 `implemented`, 1 `verified`, **zero `todo`** — and eight real Next-up briefs
> grepped against its output scored a hit count of 0. It is the **verification
> backlog**, and `implemented` work is exactly what a dispatcher must *not* hand out;
> a desk adopting it as a dispatch source sends every worker at finished work. The
> population is not a bug in this file — `statusgen --gate-scores` selects
> implemented/verified by construction — the NAME was the lie.
>
> **There is no dispatch queue here.** `deskboard dispatch` / `todo` / `next` /
> `next-up` are
> **refused** (exit 5) naming the reason, because an empty dispatch board would be
> indistinguishable from "nothing to pick up". Read Next-up from statusgen itself.

`deskboard awaiting` merges every configured repo root's awaiting-brief queue into one
board. It is the READ side of the multi-repo methodology (dispatch is a separate lane):
statusgen now emits one board per repo root, so the desk needs a single view across them.

```bash
# Documented invocation — from the tracker repo root, with the sibling checkouts in place:
deskboard awaiting            # JSON (loops consume this)
deskboard awaiting --table    # human table
deskboard nextup  --table     # deprecated alias; prints a NOTE saying so

# Point it at checkouts elsewhere (PATHS only — the repo set is compiled in):
DESK_ROOTS="example-org/tracker=/src/tracker,medici-finance/assay=/src/toolkit" \
  deskboard awaiting --table
```

JSON carries `population` (`awaiting-verification`), `populationStatuses`
(`["implemented","verified"]`), `populationNote`, and `aliasUsed` when reached through
`nextup`.

## deskboard reads — which identity, and which repos were actually read

**The reads authenticate as the session role's App.** Every `gh` call the board makes is
handed the cached App installation token for the ACCOUNT that call targets, resolved from
`$DESK_LOOP` through the shared loop-to-role table and asked for once per account. Without
it the child `gh` falls through to the HOME keyring, and under a desk config home that is
not the operator's own that account cannot authenticate: every private repo 401s. Worse on
the GraphQL path, where an unusable keyring account has been seen to report a bogus rate
limit and, for some reads, to return an EMPTY list — an absence that reads like an answer
and trips no fail-closed path. An argv the reader cannot attribute to an account gets NO
token rather than one minted for the wrong one: a mismatched installation token does not
401, it says "could not resolve to a repository", which reads like a missing repo instead
of a wrong identity.

A session with **no loop identity keeps the ambient credential** here and says so on
stderr. That asymmetry with the outward verbs is deliberate: this board is a read-only
diagnostic a human runs from a plain shell on their own login, and refusing would cost more
than it protects. Nothing it does can be written.

**A watched repo outside the App installation is per-repo could-not-check.** `deskboard
prs` reports it in `repoCoverage` (JSON) and as a `COULD NOT CHECK` line on the table,
and reads every other repo. That one error is permanent for such a repo, so failing the
sweep closed on it costs the coverage the fail-closed rule exists to protect. The demotion
is narrow by construction: a 401, a rate limit, a timeout and a parse failure all still fail
the whole run closed, because each can be transient and could be hiding rows in a repo the
desk CAN see.

## deskboard orders — the driver's standing orders

A standing order is one YAML file directly in `docs/orders/`, with a name of `a-z`, `0-9` and `-`, on the main branch of a configured
repository. The driver gives it by merging it. A repository that never had that folder has no orders. Its
work goes on as before, if its checkout can be read (see "What cannot be read").

```yaml
kind: hold                          # hold, first, job or limit
for: [verify-desk]                  # which desks; a hold without it is for every desk
items:                              # hold and first
  - example-org/app:alpha/04        #   a brief; alpha/* is the whole stream
  - example-org/app#120             #   a pull request or an issue
  - example-org/app:release         #   the next release (hold only)
until: {closed: "example-org/app#118"}
why: The command that runs these checks is being repaired.
```

| Kind | Says | Has | Who follows it |
|---|---|---|---|
| `hold` | leave these out | `items` | `deskdispatch` refuses before the claim (exit 5); `fanoutloop plan`, `deskboard dispatch` and `verifyloop plan` do not offer them |
| `first` | take these before anything else, in this order | `items`, `for` | the same three planners; the review desk reads it at boot and at every tick, and no tool sorts its queue |
| `limit` | no more than this many at once | `at-once`, `for` | `deskroster width` and `capacity`, `fanoutloop plan`, `deskboard throughput` and the repair admission of `deskdispatch` use the lower number |
| `job` | do this once | `text`, `for` | the desk, which reads it at boot and at every tick |

Every order says `why`, and in `until` what ends it: `merged` (pull requests, each merged into the
default branch of its repository), `closed` (issues),
`installed` (these desk tools are that release or a later one) or `day` (the last day it holds, UTC).
With several, all must have come. **It does not matter who brings that about:** whoever may merge that
pull request or close that issue ends the order with it. A pull request that is closed without a merge,
or merged into another branch, ends nothing. An
order that has ended does nothing, also when its issue is opened again; `deskboard orders` names it, so that somebody can delete the file.

`deskboard orders` prints what is in force, `--desk <name>` only what that desk has to follow, and
`--check <item>` exits 5 when an order holds the item and 6 when that could not be checked. An item of
a repository outside the roster is named with `CHECK`, because a misspelt one holds nothing.

**Who can give one.** The orders count as they were in the newest change of the folder that the
blessing authority (`ASSAY_BLESS_LOGIN`, by login and id) merged into main. From a later change by anybody
else only holds and limits count, on top of his. Lifting a hold, raising a limit, a job and an
order of work wait until he has merged a change of the folder, which then counts as a whole: with it he also puts into force what others changed there before. That
goes for the folder itself too: his orders stay when somebody else deletes it, and when he deletes
it, there are none. `deskboard orders` shows what waits: `NOT IN FORCE: waits for the driver's merge`,
and at an order of his that somebody took away or changed, that it stays. The reason of an order that
somebody else merged is not printed; the file has it. What is wrong in a file that does not read is not
printed either, because it can quote the file: `statusgen --lint` says it.

**What cannot be read frees nothing.** No new work starts, and the tools say why, when a file does not
read, the forge does not say who merged, a checkout is behind or has only a part of the history
(`git fetch --unshallow`), lacks folders or files of main (a clone with `--filter`), or a repository is there
and cannot be read. The orders that can be read are still shown, and what they hold is still named as held;
a job or an order of work beside one that cannot be read is shown as `NOT NOW`. That somebody took an order away or
that the driver did not merge one is said only when the changes that show it could be read. A file on main whose name holds
a control character, or that git would not check out, counts as one that cannot be read, wherever it lies, from the next change
of the folder on. The message shows its path escaped. Somebody has to rename or remove that file, and then new work
starts again when the driver has merged a change of the folder. A repository without any commit can hold no order:
it counts as read, with none, when its checkout has no main and the forge says in two ways that it is empty (GitHub: its 409 with
that message, and `isEmpty`; GitLab: no commits, and no branch). A root counts as absent only when
its folder is missing or has no repository in it. When `DESK_ROOTS` names an absent root, no new work
starts either. When it is one of the roots built into the tools, they print `ORDERS NOT READ` and start
nothing of that repository; the same goes for work of a repository that is no configured root, whether or not the work has a name. While a hold on
anything but a release is in force, work whose name no order could spell does not start. An end that cannot
be asked: a hold and a limit stay, a job and an order of work wait. Work that runs is not touched.
`statusgen --lint` (`order-reads`) finds a file that does not read before it is merged.

A workflow of the repository can ask with `internal/orders/check`, which needs only the job's token, with the
rights `contents: read`, `pull-requests: read` and, for the linked issues, `issues: read`. No
live workflow does yet. Another repository takes it as `orders-check` from the linux-amd64 desk tools of a
release. For a pull request it goes by the rules of `deskinbox merge` (see "Merging from one list"): it
exits 5, with the reason, when the pull request is held, may be about something held, names an issue or a brief in a
way that can't be read while an order holds one, or has linked issues that can't be read while an order holds an
issue. A person can still merge that one. While only releases are held, it does not read the pull request.
It sees the orders of its own repository, so an order about a pull request or a release that a
workflow handles belongs into that repository. An `installed` end never comes there, because a workflow
has no installed tools: such a hold stays in the check until the driver removes it.
Exit 0 means that nothing holds the item, and then standard output is `free: <item>`. Ask for both, so that a
program that did nothing lets nothing through.

Limits: an order holds what it names on every machine that has the repository with the order. A machine
without that repository does not know the hold, so put a hold into the repository whose work it names.
Who changed the folder is known for changes that reach main through a pull request; main has to be
protected against direct and forced pushes, and against merges by fast-forward. A dispatch on a pull request (`--pr`) is stopped by a hold on that pull request and on what it is linked to
or names in a line such as `Issue:` or `Brief:`. If it only mentions something held, or such a line or the linked issues can't be read, `deskdispatch` prints that and goes on.
GitLab leaves out linked issues that the account may not see and does not say so, so a hold on one of those stops nothing by the link.
There the tools compare the addresses of linked issues with `GITLAB_API_BASE`. Set it to the address that the server gives in its own links (its external URL), or linked issues can't be read.
If the pull request itself can't be read while such an order is in force, nothing is started. A limit lowers the numbers that a desk works from; no dispatch is refused because
of it, except by the repair admission, and `cellctl` does not read it. After more than ten changes of the folder in a row that
the driver did not merge, no new work starts until he merges one. A file that does not read and that somebody else
merged stops new work until then too, also when it is mended. `order-reads` looks at
briefs of its own repository only. A desk sees a change after its checkout was fetched; when the folder is there, a checkout
that is behind is noticed, and when it is the first order, it is not. A dry run of `deskdispatch`
does not read the orders. `reviewloop plan` reads no forge and so no orders; `deskdispatch` holds a
review. The planners leave a held brief out after the queue was cut to size, so it still takes its place there.

## deskboard scope — what the board covers, and what it does not (#359)

### Throughput: which desk is the bottleneck, and how wide it may run

A pipeline is only as fast as its narrowest stage, and until the pool widths lived in code
there was no way to say which stage that was — nor any value to move once you knew.

- **The signal — `deskboard throughput`.** Per stage (dispatch / review / verify / intake) it
  reports queue DEPTH against pool SLOTS, names the worst ratio as the bottleneck, and prints
  the exact widening command. Depths are DERIVED from `dispatch`, `actions` and `awaiting` —
  nothing re-parses the board, so the ratio always describes the queue those desks really work.
  **SLOTS is capacity, not live occupancy**: nothing in the tree counts in-flight agents, and a
  guessed occupancy would look precise while being a guess.
- **The bound on a run — `--deadline`.** A run waits at most this long for its reads (default
  `2m`; `0` waits for every one), then prints what it has and exits 0. The reads go in the
  order standing orders, stream roots, verify, dispatch, review. A stage not read in time is
  `could-not-check` with no depth. A review sweep cut short reports the count from the
  repositories that finished as a lower bound and names the others, so no widening is advised.
  The same holds, in a finished sweep too, for a PR whose blessing could not be read.
  A read left behind is not cancelled: its result is dropped, and a `statusgen` already started
  runs to its own end. Throughput does not read default-branch health or policy drift, which it
  never printed.
- **The knob — `deskroster set --role <loop> --width N`**, read back with
  `deskroster width --role <loop>`. Keyed by canonical LOOP name (`worker-desk`,
  `review-desk`, `verify-desk`, `intake-desk`, `the-desk`) through the same equivalence class
  the stop flag uses, so a rename cannot reset a pool. A set width **decays after an hour**: a
  coordinator that died cannot leave a pool permanently wide.
- **The per-class reservation — `deskroster width --role <loop> --reserve resume=N,rework=M`**
  (example-stream/05), riding the SAME entry as the width and decaying with it. It is a FLOOR,
  not a cap: `fanoutloop plan` classifies its queue into resume / rework / fresh and states
  `fresh capped at <width-reserve> by reservation` only while a reserved class actually has an
  item waiting — never idling a slot for a class with nothing queued. worker-desk ships
  `resume=2` (protecting orphan-PR resumes, the highest-priority source) and `rework=0`.
  `deskboard throughput` prints the same reservation as an extra column beside the width it
  never subtracts from.
  - **`fanoutloop plan` reconciles every fresh row against the repo's open+merged PRs** (#1339),
    ONE list read per run, keyed on each PR's `Brief:` trailer (never a branch name). A board cell
    is unreliable as an eligibility signal — a merged brief reads `todo` until a separate
    `statusgen reconcile` flips it (#1175) — so a row whose brief already MERGED is printed under a
    `LANDED-UNRECONCILED` heading (with its PR number) and NEVER dispatched, a row with an OPEN PR
    is routed to the resume lane, and only unrepresented rows are dispatched. If the repo can't be
    resolved (`--repo`, else the configured-roots map, else the checkout's origin) or the PR read
    fails, the fresh lane is HELD with a `FRESH LANE HELD:` line — could-not-check is not
    no-PR-exists. The PR-list transport is DEFERRED like the orphan sweep — the closed forge
    surface ships no forge-CLI call and the typed open+merged-changes op is the cutover work — so
    until it is wired the shipped `plan` performs no forge read and offers rows as before; the
    classification, repo resolution and one-read reduction are in place, ready to activate.
  - **The repair (`rework`) floor is ENFORCED at the dispatch boundary** (example-stream/18),
    OPT-IN via `ASSAY_REPAIR_ADMISSION=on` (recorded policy `repair-admission-v1`). With it on,
    `deskdispatch` holds a **fresh** dispatch — exit 5, naming the waiting repair — that would
    drop the free slots to or below the floor while a repair obligation is RUNNABLE (assignable
    now, from the reconciled `docs/streams/repair-obligations.jsonl`); the repair is admitted. The
    gate serialises across dispatchers with a compare-and-swap lease in the same claim backend
    (a process mutex would serialise one host and nothing across two), and its recovery order is
    reserve → item-claim → release: a crash before the item claim leaks no slot (the item claim is
    the durable occupancy; the lease is TTL-bounded) and the item-claim CAS makes a resume
    idempotent, so no worker is duplicated. Unreadable occupancy/demand is a visible
    could-not-check (exit 6), never a fabricated free slot; one unreadable line in a repair log is
    enough, and the refusal names its file and line. `fanoutloop plan` prints the same evaluator's
    answer as `admission preview`, with the gate on or off: HOLD or ADMIT for a fresh item and for a
    repair, with the first waiting repair named. The preview holds nothing. **Limits:** it enforces the rework
    floor only (the resume floor's orphan-PR demand is a forge read outside the gate's offline
    envelope and stays the planner's advisory line); occupancy is the target repo's claim
    namespace (a multi-repo pool is counted per namespace, over-counting toward HOLD, the safe
    direction); and a raw harness launch outside `deskdispatch` is outside this enforcement.
    **Rollback:** unset `ASSAY_REPAIR_ADMISSION` (or pin the prior binary) — the gate is then
    inert with no state to unwind, and repair obligations remain readable by the older reader.
- **The bound.** A width the role's write budget or the shared App token's concurrency ceiling
  cannot carry is **refused (exit 5) naming the maximum it will accept**. Widening buys no
  budget — every meter in the rate limiter applies to the wider pool unchanged — and an **open
  circuit breaker pins the width at what is already in flight** until it clears. Narrowing never
  kills a running agent: it stops refills and the pool converges as work lands.
- **Defaults live in ONE place** (`internal/deskkit/width.go`), with the argument for each number
  beside it and a test pinning the values. The desk skill bodies point at that table instead of
  stating a number that could drift from it.
- **Self-reported resource vitals — `deskroster set --tokens N --context-pct P --session-age-seconds S
  --subagents N --model ID`** (example-stream/13), one more field a session can set on its OWN
  roster beacon alongside `--role`/`--repo …`. Each flag is independent and optional: omit one to
  leave that field `null` (not collected this tick), pass the literal `unknown` to record
  `could-not-check` (the source read failed), or pass the real reading — including a measured `0`,
  which round-trips as a real zero rather than "unset". `desksupervise status --json` joins these
  onto the holder's claim as the `resource` block, filling what used to be a permanently
  `could-not-check` `tokens` stub. `--session` (explicit or env-resolved) must resolve to a single
  path segment — no `/`, no `..` — or `set` refuses (exit 5) rather than silently joining it into
  the beacon path.

### Scope: what the board covers

The board sweeps a **compiled-in** repo set. Rendering a confident, complete-looking
list of a subset means "no PRs in that repo" and "that repo is not read at all" produce
the same output, so a merge-ready PR in an unwatched repo is not missed — it is
structurally invisible, and nothing knows to alert. Two halves:

- **Every sweeping verb states its scope.** `review-queue` (requested/admitted/population in its observation), `prs`, `actions`, `queue`, `health`, `scope`,
  `policydrift`, `stalled` and `throughput` carry a `scope` object in the JSON header (repos, count, source) and
  print one scope line on `--table`. Verbs taking an explicit repo or document (`change`, `reviews`, `diff`,
  `files`, `milestones`) **omit** the field entirely — absent means "swept nothing", never "the set was
  empty". This sentence is not prose upkeep: `TestReadme_SweepingVerbSentence_359` fails
  if it names a subset of the verbs `verbScopeClass` declares as repo-sweeping — the
  defect this whole section is about, committed in its own documentation.
- **`deskboard scope` reconciles.** It derives the owner set from the watched repos,
  asks GitHub which repos under those owners have open PRs, and prints an `UNWATCHED:`
  line per repo the board does not read, with the oldest PR's age. A search it could
  not perform is exit 6 — never a clean report.

```bash
deskboard scope --table
# UNWATCHED: other-org/unwatched-repo has 1 open PR(s) the board does not read — oldest #1, open 369h
# scope-check: 9 watched · 9 repo(s) with open PRs observed under example-org, medici-finance · 3 UNWATCHED · observed via `gh search prs` under the CALLER'S token: repos it cannot see, and any owner outside the list above, are NOT observable here and are not counted in UNWATCHED
```

**What `scope` itself cannot see, said out loud.** `gh search prs` returns no rows *and
no error* for a repo the caller's token cannot read (private repo, App not installed, org
SSO not authorised), and it is only ever asked about the owners derived from the watched
set. So `gap: false` means **no gap was observed**, not **no gap exists** — the clause
above (JSON: `observabilityBound`) states that bound in-band, rather than letting the
reconciliation verb reproduce, one level up, the confident-subset defect it exists to
close.

**The temporal half of the same defect.** A review sweep covers what is open when it
starts and nothing ages an older PR back into view: measured 2026-08-02, every PR opened
after ~13:23 was reviewed and three opened before it never were, one of them another
window's work. `deskboard actions` now names any PR with **no reviewer verdict at any
head** that has been open past `--unreviewed-threshold` (default 30m):

```
UNREVIEWED: #391 has been open 47m with NO assay-reviewer-app[bot] verdict at any head (>30m0s) — a sweep starting now will not backfill it; pick it up explicitly
```

This line is a **neglect alarm, never the review trigger**: a fresh PR classifies
`NEEDS-REVIEW` immediately, at any age, and the desk's cadenced
`actions --delta --quiet` sweep is what dispatches it. The alarm firing means the
trigger path missed a PR. (The default was 2h while the quiet cadence loop had no
classified sweep — `--delta`/`--quiet` existed only on verbs without review state — so
this alarm was the desk's first loud signal and 2h had become the de-facto review
latency. 30m keeps it well past a healthy ~5-minute cadence while making a dead
trigger path loud in half an hour.)

The age is itself a three-state read. A never-reviewed PR whose `createdAt` is missing or
unparseable can be neither confirmed nor cleared against the threshold, so it gets its own
line rather than dropping out of the alarm — otherwise it renders as an ordinary
`NEEDS-REVIEW` row with a blank `OPEN` column and "never reviewed, age unknown" looks
exactly like "reviewed and fine":

```
UNREVIEWED-AGE-UNKNOWN: #391 has NO assay-reviewer-app[bot] verdict at any head and its open age could NOT be read (createdAt missing or unparseable) — it cannot be cleared against the 30m0s threshold; check it by hand
```

It is counted separately (`unreviewedAgeUnknownCount` / `unreviewedAgeUnknownPRs`, both
absent when empty) and deliberately **not** folded into `unreviewedCount`, which means
"aged past the threshold" — a measured claim that an unmeasured row must not join.

Silent on an ordinary board: a PR opened minutes ago, and any PR that *was* reviewed,
raise nothing — "reviewed and waiting" is not "never seen", and only the second is an
alarm. Neither line appears when every open PR has been looked at.

| Knob | Meaning |
|------|---------|
| `DESK_ROOTS` | `"<owner>/<repo>=<path>,…"` — overrides root **paths**, replacing the defaults (`.` for tracker, `../assay`). A repo outside the fixed C-4 set is **refused** (exit 5): env configures location, never trust. |
| `STATUSGEN_BIN` | The statusgen binary to exec. Default: `statusgen` on `PATH` — install the **pinned** release; format and rules in [`docs/distribution.md` § the `.assay-versions` pin file](../../docs/distribution.md#the-assay-versions-pin-file). |

**It runs the pinned binary, never a source tree.** The canonical `statusgen` source is
[`statusgen/`](../../statusgen/README.md) at this repo's root; every consumer — including
this one — takes it as a **pinned release binary** verified by sha256 against
`.assay-versions`. `nextup` therefore execs the installed `statusgen` and never `go run`s a
checked-out copy, so the board is always generated by the binary the pin names.

> This paragraph previously described a `tools/statusgen` frozen copy with CI-tripwired Go
> files. That layout was the **consumer** repo's, and it has since been deleted there
> (verified 2026-08-02: `example-org/tracker` has no `tools/statusgen`), and
> it never existed in this repo at all. The dead
> `tools/statusgen/README.md` link is fixed above. Neither was visible to `--lint`'s
> linkcheck, which walks `docs/**` only — see
> [#274](https://github.com/medici-finance/assay/issues/274) finding 4.

**Fail-closed (C-10), and this one is the point of the subcommand.** ANY root error —
unreadable root, a root with no `docs/streams/`, a non-zero statusgen exit, unparseable
`--gate-scores` JSON, a missing `.assay-versions` statusgen pin — aborts the whole run
with a non-zero exit naming the root. It never warns-and-continues, because a partial
board is *worse* than no board: a short queue reads as "nothing open" and the desk acts
on it. For the same reason the empty board states how many roots it read rather than
printing nothing, and the coverage lines print the **resolved** root path, so `roots`
and every row's `root` name the same directory.

**The statusgen pin is discovered, not compiled in (#511).** `nextup` reads
`.assay-versions` from *whichever* configured root actually carries the file — it walks
the resolved roots in their sorted order and uses the first one with a readable pin —
rather than requiring one specific repo (`example-org/tracker`) to be
among the configured roots. That used to make the board unrunnable for any adopter whose
`DESK_ROOTS` names only their own repo: the only way to satisfy the old check was naming
a third party's repo in `DESK_ROOTS` too, which in turn required widening
`ASSAY_ALLOWED_REPOS` — the desk's *write* authority — just to read a version pin. A root
with no pin file is not an error (the statusgen source repo itself never
carries one); a root whose pin file is present but unreadable or malformed fails closed
immediately, naming that root. The repo the pin actually came from rides in the JSON as
`statusgenPinRepo` and in the `--table` header line.

**Validating a pin file.** `deskpins --check --root <dir>` (built by `make desk-build` into
`tools/desk/dist/`) validates `<dir>/.assay-versions` against the published contract
([`docs/distribution.md` § the `.assay-versions` pin file](../../docs/distribution.md#the-assay-versions-pin-file))
and reports three-state — `checked-clean` / `checked-failed` / `could-not-check` — rejecting a
missing sha256, a malformed or non-namespaced tag, and a duplicate artifact **name** (the
identical-tag/sha `statusgen` + `statusgen-linux-amd64` pair is NOT a duplicate). The generalised
reader behind it (`deskkit.ArtifactPin`, with `StatusgenPin` a thin wrapper) preserves the
trailing-space prefix match, so a lookup for `desk-tools` never matches `desk-tools-linux-amd64`.

**Repo attribution must agree with configuration.** Multi-root statusgen stamps each
`--gate-scores` row with the repo the root itself declares (stream `repo:` frontmatter).
That declaration is checked against the repo the root was *configured* under, never
preferred over it: a disagreement is fail-closed (exit 6) naming both sides. Otherwise a
checkout could re-attribute its briefs to any repo string — including one `DESK_ROOTS`
would have refused outright — and silent misattribution is the failure this board exists
to eliminate. A row with no `repo` field (pre-multi-root statusgen) takes the configured
repo.

Version skew between the running statusgen and the `.assay-versions` pin is **reported,
not fatal**: `statusgenSkew` in the JSON header and a `WARN` line on `--table`. The line
advises a reinstall only when the running statusgen is behind the pin.
`--gate-scores` is per-root regardless of statusgen version, so refusing would cost
availability for no correctness gain — but the skew stays visible so it cannot rot.

## Merging from one list

`deskinbox merge` is for the driver, in his own terminal and with his own `gh` login. It shows
the open pull requests that the review desk released and that nothing holds, asks which ones to
merge, asks once more, and merges them one by one:

```
deskinbox merge                 # the repositories of the roster
deskinbox merge owner/repo ...  # only these of them
```

- Answer with `all`, `all except 3 7`, or numbers such as `1 4 6-9`. Enter alone merges nothing.
- A risky one is marked with `!` and the reason. `all` and ranges never take it: type its own
  number, for example `all 12 except 3`.
- `everything`, also `everything except 3 7`, takes the marked ones, too, names each of them again with
  its reason, and goes on only if you type how many it merges. One that only a person approved, or that
  could not be read in full, still needs its own number.
- In the list is only what the reviewer App has approved at its current commit, has passed its
  security review where one is needed, has no open request for changes, has only finished and green
  checks, has no conflict, and is not held by an order. A request for changes at the current commit
  is answered by a new commit, or in one of the three ways that `deskflip` accepts. What only a
  listed person other than the author has approved is shown, too, but marked.
- Whatever could not be read is not ready. Below the list stands what waits and for what, with the
  numbers. That includes a released one that GitHub itself would not merge, because it still counts a
  request for changes by anybody until the same account approves. Drafts are only counted.
- Each one is read again right before its merge, and the merge names the commit from the list. One
  that changed is left out and named. If GitHub's answer is unclear, the run stops and says where.
- It merges with a merge commit. It never approves, dismisses, marks ready or deletes a branch.
- Marked is what touches a place that the repository's `.assay-surfaces` names, workflows, what
  agents read as their instructions, or a brief that is there already. Marked is also what comes from
  outside, belongs to a brief with a risk mark, has a risk label or is very large. A repository
  without that file gets a mark on everything but the records of runs.
- Of a text by somebody else, such as a title, it prints only characters that show something, and
  cuts it so that it does not reach the end of the line. What goes on in the next line starts with a bar.
- It follows the standing orders in `docs/orders` of every repository of the roster, whichever ones it
  is started for. An order holds a pull request by its number, by an issue that GitHub links to it, and
  by a line for its issue or brief in the description (`Issue:`, `Fixes:`, `Closes:`, `Resolves:`,
  `Brief:`, `Cross-repo-brief:`). A brief in such a line is held whichever repository's order names it.
- While an order holds an issue, a pull request is not ready if a line for an issue has a number but can't
  be read, or if its linked issues can't; while one holds a brief, if a line for a brief can't be read.
- One that only has the words for a held thing somewhere in its title, its description or the name of its
  branch gets the mark "may be about": the number of the issue, the name of the stream and the number of
  the brief, or the name of a held stream in the branch, in a line with "brief" or before a number. A
  mention in other words or signs may not be seen, such as "the seventh brief", the 5 in a range 3-7 or an
  address with %-codes. Commit messages and the names of files are not read.
  So a pull request that names nothing looks free. A hold by its own number has no such limit.
- A repository that ever had an order needs a freshly fetched clone with its whole history
  here, named in `DESK_ROOTS=owner/repo=folder`. While an order could be missing, nothing is offered, and
  one line for each cause names the repositories. Give your login access to them, fetch the clone, or take them
  out of `ASSAY_ALLOWED_REPOS`: their orders no longer count then. An empty repository needs none of that.
  Without a clone, only GitHub's list of changes says that a repository never had one, and that list
  does not show a folder that a merge commit dropped.
- It refuses sessions that show themselves as a desk, agent or workflow, a machine where `/bin/ps`
  gives no list with this program in it, and every login but the roster's `ASSAY_BLESS_LOGIN`. It is not a barrier against a program that runs as the driver. If its
  input or output is not a terminal, it only lists.

It exits 0 when everything chosen was merged, or nothing was chosen; 5 when some were left out or
the run was refused; and 6 when it stopped, or something for the list could not be read.

## Delivering human inbox changes

A polling consumer can use `deskinbox changes --consumer morning-inbox owner/repo`.
Use the same consumer name and repository set across sessions. Repository order and
duplicate arguments do not affect the cursor. Each successful read returns a JSON
object with an `events` array. A nonempty batch includes a `receipt`.

- `ready` offers a newly actionable human request.
- `changed` replaces an earlier offer when its act or evidence changes.
- `withdrawn` cancels an earlier offer by issue ID and omits the obsolete action.
- `reminder` repeats an acknowledged, outstanding act after an optional interval,
  such as `--remind-after 24h`. The interval starts again at acknowledgement.

After the **whole batch** reaches its destination, the consumer runs
`deskinbox changes --consumer morning-inbox --ack RECEIPT owner/repo`. Reading
alone leaves delivery pending. If a process restarts or a delivery fails, poll
again. A newer observation can supersede the pending receipt. The consumer
can use each event's stable issue ID to update or withdraw a previously displayed
request. An empty array requires no delivery or acknowledgement.

An issue whose action state cannot be verified, or a repository whose issues
cannot be listed, fails on its own. The batch lists it under `could_not_check`
with its ID, owner and the act that clears it, and stderr carries one
`could-not-check` line for each. It yields no event: it is never offered as
ready, and an earlier offer or delivery for it is neither withdrawn nor
replaced until a later poll verifies it. An unacknowledged offer or withdrawal
for it stays pending as held, which supersedes the receipt that carried it.
Acknowledging a later receipt never confirms a held entry: once a poll can
check the item again, its act is offered again as `changed` or its withdrawal
is sent. The verified events are still delivered under the receipt. Only a poll in which no repository could be listed
exits 6 and preserves the cursor. Acknowledgement uses local state and requires
no new forge read.

On GitHub a poll reads its issues together: one query answers for up to a hundred
issues of a repository, with their comments and the time of the last edit, and the
default branch, the briefs that the replies name and the sign-off cards are read once
per repository. The queue itself is one list of the issues that carry any of the labels, a
hundred to a request; where GitHub does not give that list, or it is not proven whole, all open
issues are listed as before. A repository whose label names go on past a hundred pages is could-not-check. Every poll judges what the forge says at that time; nothing
that a poll read is kept for the next one. Issues that the shared query does not give whole
are asked for again in smaller queries, for as long as each round gives at least half of them, and
then each on its own, however many they are. When the text of an issue is read again and has
changed, so is the time of its last edit. When GitHub's limit for queries is used up, no more queries are sent;
the issue itself is still read on its own, which GitHub counts against another limit, and an issue
that cannot be judged without its history is could-not-check. A used-up limit for those reads ends
them for that repository, even one that soon passes: its other lost issues are not read on their
own again in that poll. On
GitLab every issue is read on its own, and a refused read costs that issue alone.
`deskinbox html` reads its issues together too, but goes on with its single reads after such a
refusal. Its Flow section comes from `statusgen` and `deskboard`, whose own reads are not part of
this.

A corrupt cursor error names its file in the desk state directory under
`inbox-changes/<scope>/cursor.json`. To recover, pause that consumer, move the
named file aside for inspection and resume polling. The next complete poll
offers every currently ready act again.

The cursor refuses a scope directory, or its `inbox-changes` parent, that is a
link, belongs to another user or is open to group or others, and it refuses a
cursor or lock file that is a link. The error names the directory; for a mode
refusal, run `chmod 700` on it and poll again.

## deskboard `--delta` / `--quiet` — console discipline

The standing desk windows sweep the board every loop and print the whole thing each time,
so the signal — a needs-decision item, a verdict, an exception — drowns in iteration
noise. `--delta` and `--quiet` reshape stdout on `prs`, `actions`, `queue`, and `nextup`:

```bash
deskboard prs --quiet           # prs: 51 open (48 draft) | Δ +2 ~1 -1 | 3 ci-red/conflicting (see `actions` for the ACTION class)
deskboard prs --delta           # only the rows that CHANGED since the last invocation
deskboard prs --quiet --delta   # the quiet line first, then the changed rows
deskboard actions --quiet --delta   # the CLASSIFIED board's quiet line + changed rows —
                                    # the review desk's cadence sweep (see below)
```

**`actions` is the review desk's cadence verb.** Its quiet line counts
**NEEDS-REVIEW + RE-REVIEW** — the dispatch gate — so one
`deskboard actions --delta --quiet` per cadence tick surfaces a fresh PR as actionable
within one tick, **at any age**. (Before `actions` carried these flags, the quiet loop
could only sweep `prs`, whose payload has no review state — so the first loud "this PR
was missed" signal was the UNREVIEWED neglect banner at the threshold age, and the
neglect alarm had become the de-facto review trigger.) The quiet line's summary also
restates the standing counts every sweep — MERGE-NOW / FLIP buckets and the
UNREVIEWED / DECAY alarms — because `--delta` silences an unchanged row after its first
sighting and those are standing duties, not transitions. Row signatures track
classification state (action, draft, CI counts, risk/security/human-gate); ages, score
and note are deliberately excluded so the ordinary passage of time never marks every
row changed.

| Flag | Behaviour |
|------|-----------|
| `--delta` | Prints only rows that are **new (`+`), field-changed (`~`), or removed (`-`)** since the prior invocation. Nothing moved → one `no change (N items unchanged)` line. A repo whose open PRs were not all read gets a `could-not-check` line: its rows that were not seen stay in the snapshot and are not reported as removed. |
| `--quiet` | One line: the state-bucket summary, the `Δ` segment, and a labelled attention count. Prints **no rows** — by design. Composable with `--delta`. |

Both select the **text** path; they are refused (exit 5) on a subcommand that does not
support them, so a desk that relied on a flag for noise discipline never has it silently
ignored. Machine consumers pass neither and keep the JSON output unchanged.

The third segment is **not** a repeat of the summary count. Each subcommand labels the
subset it can actually prove: `prs` counts only CI-red / un-mergeable rows, because the
`prs` payload carries no review state — the full ACTION class needs `deskboard actions`.
`actions` counts `NEEDS-REVIEW + RE-REVIEW` (the review desk's dispatch gate);
`nextup` counts `todo + in-progress`; `queue` counts the verify-gate issues, which are
actionable by definition.

**The baseline is what the desk was SHOWN, not what the tool read.** A `--quiet`-only run
prints counts, never rows, so it does **not** advance the snapshot. Its `Δ` segment is an
unread badge that persists — and keeps accumulating — until a run actually renders the
rows. The consuming runs are `--delta` and `--quiet --delta`; `--quiet` alone always holds
(recorded in the audit line as `snapshot=held(quiet-only)`).

Without that hold, the natural loop shape would eat its own signal: a quiet line says
`Δ +1`, the desk drills in with `--delta`, and the follow-up compares against the
already-advanced state and answers `no change` — the new row unrecoverable through the
delta path. That is the fail-**dangerous** direction (PR #483 review, finding 3), pinned by
`TestQuietOnly_HoldsBaseline`.

**The snapshot, and why every failure is noisy.** State lives in
`~/.config/assay/snapshots/<sub>-<repoSetHash>.json`, keyed by (subcommand, repo set)
so a changed `DESK_ROOTS` can never diff against the wrong baseline. The fail-**dangerous**
direction is a bad diff that HIDES a new actionable row while the tool exits 0, so every
unassessable path falls back to FULL output with a label — the #236 lesson applied to
stdout. What each state prints differs by flag, because `--quiet` alone has no rows to
fall back to:

| Snapshot state | `--delta` (with or without `--quiet`) | `--quiet` alone |
|----------------|---------------------------------------|-----------------|
| absent | full output + `first run — no prior snapshot` | `Δ first run` — the label, never a `Δ 0`; baseline **held** |
| corrupt / unreadable / schema-mismatched | full output + `snapshot reset` (the bad file is overwritten by this run, healing it) | `Δ reset`; baseline **held** (the bad file is left for the next rendering run to heal) |
| state dir unresolvable, or a report shape its extractor cannot read | full output + a reset label + a `WARNING` on stderr | identical — this path renders the full report and warns regardless of flag |
| usable | the delta rows, or `no change (N items unchanged)` | `Δ +a ~c -r`, or `Δ 0` |

Read together: **`--delta` never prints an empty diff, and `--quiet` never prints a `Δ` it
did not verify** — on an untrusted baseline it names the state (`Δ first run` / `Δ reset`)
instead of quoting a zero. The tool may be noisy by accident, never quiet by accident. The
corollary of the hold is that a quiet-**only** loop keeps reporting `Δ first run` rather
than adopting an unseen board as already-seen; one `--delta` establishes the baseline.

Snapshots advance **only on a successful full read that rendered the rows** — deskboard's
fetchers are already fail-closed (C-10), so a `gh`/API error aborts (exit 6) before a
partial read could poison the baseline, and the next diff is always against known-good
state the desk has seen. Each run still writes its mandatory audit line (C-5), with the
delta recorded in `Detail` (`delta=+2~1-0`, `delta=first-run`, `delta=reset`, plus
` snapshot=held(quiet-only)` on a non-consuming run).

**Known limit.** Both modes report *transitions*, not standing state: a row that has been
actionable for days is silent after its first sighting, and the quiet line's count gives no
way to enumerate it. A window that owes a class-1 "always print actionable" contract needs a
periodic full sweep (`--table`, or `deskboard actions`) alongside the quiet loop.

The **skill half** of this — the one-line-per-quiet-iteration console contract the role
windows adopt, since no binary can gate what the model prints between tool calls — is the
console noise floor, tracked in the desk-tools operator notes.

## Cell lifecycle model — `internal/cellcadence/lifecycle.go`

`cellctl up`, `reconcile`, `down` and the interactive-owner settle used to each decide, in their own
code, whether a recorded role owner is the process now running and whether a checkpoint is the one
that owner wrote. Those judgments now live in one pure model in `internal/cellcadence`; the
`cellctl` files are adapters that read the process table, the lease and the checkpoint, call the
model, and act on its decision. The model has no file, process or lock access.

| Judgment | Function | Used by |
|---|---|---|
| One recorded process vs a probe of its pid: gone / unreadable / no recorded start / reused / same | `JudgeProcess`, `ClassifyProcesses` | `reconcile` (`inventoryRecord`, `liveLeaseHolders`), `up` stale probe, `verifySurface` |
| Owner generation: is this checkpoint the one the signalled owner wrote | `Generation.Attributes`, `Generation.OwnsUnfinished` | `down` settle; `Lease.RecordStopped` |
| One reading of a signalled interactive owner: done / read again / refuse / record the stop | `JudgeSettle` | `settleOnce` |
| `up --plan` class and plannability, and the (state, class) preconditions `up --apply` re-measures | `RoleObservation` | `upProbe`, `planPreconditions` |

A pid alone never identifies a process; the pid and start time together do, and an unreadable
start time or a missing observation is `could-not-check`, never dead, free or owned. The
`RecordStopped` checkpoint writer takes the owner `Generation` (pid, start time, and the
checkpoint sequence and start read before `down` signalled anyone) and refuses a checkpoint of
another generation, so a repeated `down` cannot finish a replacement owner's record. This keeps
the #6251 repair (the checkpoint down read binds an owner whose lease record left with the lease)
as a characterization case in `TestCellLifecycleMatrix`. Nothing changes in the plan or result
schemas, exit codes or verbs. Independent checks at other trust boundaries stay where they are:
`cellstop` re-reads the kernel start time right before any signal, `RecordStopped` re-checks the
generation under the lease it holds, and `cellop` re-measures plan preconditions at apply.
`TestCellLifecycleClassGuard` parses the production source and rejects a second start-time
judgment, a checkpoint writer outside `Run`/`RunInteractive`/`RecordStopped`, a `RecordStopped`
call without a settle decision or with a bare pid, and a class precondition built outside
`planPreconditions`; its committed plants are in `internal/cellcadence/testdata/lifecycle_plant`.

## Build & install

```bash
make desk-build          # unprivileged local build → tools/desk/dist/ (agents/CI ok)
sudo make desk-install   # HUMAN ONLY — see below
```

**`sudo make desk-install` is a HUMAN act (C-1).** Agents never run it. It installs
each `cmd/*` binary to `/opt/desk-tools/bin/<tool>`, **root-owned 0755** — the sudo
password is the manual permission gate; agents cannot write there. It stamps each
binary with `-ldflags "-X …/deskkit.SourceSHA=<sha> -X …/deskkit.BuiltAt=<ts>"` and
writes `/opt/desk-tools/bin/MANIFEST.sha256` **beside the installed binaries** for drift
verification. That manifest describes only what is installed on this machine, and it lives with
those bytes, in the same `<sha256>  <path>` shape as the `MANIFEST.sha256` release tarballs
carry at their root once the release workflow's manifest step (#6604) has cut a release; no
release published before that step ships one, so after extracting such a tarball over the dir,
rerun `sudo make desk-manifest` or install with `deskinstall` to rewrite the manifest. `deskinstall` writes one from the bytes it
places, and lists only those: a binary installed into the same dir by another route (a
standalone `statusgen`, say) is reported as present but not listed by
`python3 -B -m tools.release.desk_manifest check`, though `sha256sum -c` passes. The older location,
`tools/desk/MANIFEST.sha256` in the source tree, outlived every reinstall and went on describing a
build that was no longer installed (#6604); `desk-manifest` now deletes it. Which file hashes which
release artifact (`checksums.txt` versus the tarball manifest) is set out in
[distribution.md](../../docs/distribution.md#the-umbrella-version).

**The normal way to install a pinned release** on macOS and Linux is one command, from any folder, and
it is a HUMAN act as well:

```bash
sudo /opt/desk-tools/bin/deskinstall --pinned <checkout>
```

It installs what the checkout's origin pins on main and checks the release workflow's attestation as
well as the sha256 ([adopting-assay.md](../../docs/adopting-assay.md#one-command-for-the-operators-own-machine)).
`make` targets run with `sudo` run the checkout's own Makefile as root; keep them for a first install.

The install target builds as the invoking user (`$SUDO_USER`) and then installs the
result as root, so the module cache is not written as root. Both `desk-build` and
`desk-install` guard the `cmd/*` glob and succeed with zero commands present (as today,
before briefs 02-05/07 add binaries).

**On Windows**, the same targets are driven by
[`scripts/build-windows.ps1`](../../scripts/build-windows.ps1) — a PowerShell script,
so no `nmake`, Visual Studio build tools, or `make` are needed (only PowerShell + the Go
toolchain, which every target already requires):

```powershell
pwsh -File scripts/build-windows.ps1 desk-build       # → tools/desk/dist/<tool>.exe
pwsh -File scripts/build-windows.ps1 desk-install      # per-user install into %LOCALAPPDATA%\Assay\bin
pwsh -File scripts/build-windows.ps1 -Help             # all targets + options
```

It mirrors the Makefile's `.PHONY` target set exactly. Windows `desk-install` is a
**per-user** install (into `%LOCALAPPDATA%\Assay\bin`) and needs no elevation — it is not
the human-only root install the Unix `sudo make desk-install` is. The Go tools already
cross-compile, so this is orchestration + Windows path handling (`.exe` suffixes,
`Get-FileHash` manifests), not new build logic. The two files are kept from drifting by
[`tools/winparity`](../winparity/README.md), which asserts the script's target set equals
the Makefile's `.PHONY` set (run `cd tools/winparity && go run . --root ../..`, exit 0 = in
parity); the Windows script runs that guard as a preflight before any target.

## deskapps — the GitHub App Manifest-flow installer (example-stream/02)

`deskapps init --tier team|family [--org <login>] [--owner org|me] [--prefix <name>] [--port 41873] [--no-browser] [--dry-run]`
serves the loopback page (`http://127.0.0.1:<port>/`, `127.0.0.1` ONLY — never `0.0.0.0` or
`::`) that drives GitHub's App Manifest flow end to end: it posts the tier's manifest JSON to
GitHub's own new-App page, receives the redirect at `/callback`, exchanges the one-hour code
for the App's credentials (`POST /app-manifests/{code}/conversions`), and writes the PEM
(0600, never printed/logged/rendered), `apps.env` (App id, client id, webhook secret, plus
the brief-01 `<ROLE>_APP=`/`READ_APP=` role bindings) and `apps.state.json`
(`deskapps-state-v1`, the per-App state machine). `--dry-run` prints the planned URL and App
rows without touching the network; every other test and CI invocation runs with
`--no-browser`. `resume`, `status` and `avatar` are later briefs (03, 04, 06).

The single control behind `/callback` is the per-row state nonce: an unmatched `state`
refuses (403) before any conversion is attempted. The independent second layer is the owner
check on the conversion result (the `gh` login on the personal path, the org on the org
path), which fails closed on an empty owner and writes nothing on a mismatch; the loopback
bind is a precondition of the nonce, not a layer behind it. Full reference, the tier
manifests' exact permission sets, the trust boundaries, and the design.md §9 measured
facts (blocked on live GitHub access — see that file) are in
[`docs/desk-tools/deskapps.md`](../../docs/desk-tools/deskapps.md).

## deskpost — the reviewer App's verdict / comment / ready-flip (brief 03)

`deskpost` posts the review verdict, plain comments, and the draft→ready flip **AS the
reviewer App** (`assay-reviewer-app[bot]`) — the review-gate identity a plain
worker session cannot post as (the stronger "unforgeable"
framing is retired — `docs/adopting-assay.md` §1a, `docs/messaging-guide.md`. The
same retired phrase still sits in `deskpost`'s own source comments; that residue is
tracked in #395, not fixed here). The reviewer App is one of the seven-App **assay** desk-App
family (reviewer / worker / verifier / desk / issue-loop / intake-loop / cell-issues — the last
is the write-issues App, mintable only by explicit name, never a loop's default); the canonical
provisioning record — App IDs and installation IDs — lives in operator-private deployment
config, not in this tree. The App ID is never baked into source: it comes from per-deployment
config (`REVIEWER_APP_ID`, exported by the config home's `apps.env`) and `deskpost` fails loud
if it is unset. It absorbs the App-token mint from
`~/.claude/skills/pr-review-desk/mint-reviewer-token.go` (same env: `REVIEWER_APP_ID`,
`REVIEWER_INSTALL_ID`, `REVIEWER_PEM`; same endpoints) but holds the installation
token **in memory only** — it mints fresh per invocation and never caches it to disk.

```bash
deskpost review  <owner/repo> <pr>     --verdict approve|request-changes --head <full-40-or-64-char-sha> --body-file F
deskpost comment <owner/repo> <number> --body-file F     # <number> = a PR **or** an issue
deskpost ready   <owner/repo> <pr>
deskpost finish  review|security-review <owner/repo> <pr> … --claim <claim key>   # post + confirm + release — see below

# modifiers, accepted by all three verbs, both off by default:
deskpost review  ... --dry-run        # run every check, stop before the write
deskpost review  ... --wait 30m       # ride out a rate-limit refusal instead of falling back
```

**`--dry-run` — rehearse the write for free (#355).** Runs every check in the same order the
real invocation does and stops immediately before the one mutating call: exit 0, audited
`dryrun`, a result class **neither meter counts** (deskkit `chargesBudget` and
`breakerIgnores` both exclude it, same treatment `deskrelease --dry-run` got in #214). It
waives nothing — a body that a real post would refuse, a dry run refuses identically, with
the same exit code and the same audit line.

Why it exists: before it, the only way to discover that a body would be refused was to
**spend a charged attempt**, one offender at a time. #355 records the ratchet — 49 → 37 → 33
characters across three charged attempts on a single body — and its consequence: the
pressure to get past the scanner led a reviewer to split the reviewed PR's **own head SHA**
across a backtick boundary, corrupting the one field a verdict's verifiability rests on. Free
rehearsal removes the pressure without loosening a single check.

**`--wait <dur>` — the budget refusal degrades to waiting, not to a weaker command (#197).**
On exit 4, waits in-tool up to `<dur>` (max 90m — the budget window is a rolling hour) for
the budget to free, then retries. Bounded and explicit: a retry-after longer than `<dur>`
returns the plain exit 4 and says why.

Keep the verdict pinned to the reviewed commit with `--head`. A direct forge review can
land on a different commit if the branch advances during the wait (#197). A rate-limited
attempt does not charge the budget or count toward the non-progress breaker (#209).

`--dry-run` and `--wait` are mutually exclusive (a rehearsal has no write to wait for).

**`deskpr create/update/edit --check` and `deskreply --dry-run` — the same offline-first
family, one flag apiece (brief 27).** Every measured top body/schema refusal class in
`deskpost`, `deskpr` and `deskreply` now names the offline check that would have caught it,
so an operator mid-refusal reads the pointer in the refusal text rather than finding it
later in `--help`.

- `deskpr create --check` is **offline by construction**, not a rehearsal of the real call:
  it runs every LOCAL gate a real `create` runs — flag validity, branch state, the
  `Brief:`/`Issue:` trailer, the secret scan, the public-repo self-containment scan, the
  push-transport gate, the **publish-identity gate** (every commit
  `refs/remotes/origin/<base>..HEAD` would publish is authored **and** committed by the
  session role's bound identity — issue #1490) — and stops **before** minting a token or
  opening any connection.
  Exit 0 only when every local gate passed; a failing gate returns its own refusal with its
  own exit code, so `--check` is a gate run early, never a preview that can disagree with
  the real write path. A category it cannot decide offline (chiefly a bare `#N` reference,
  which needs a number from the forge to compare against) is reported as **not checked**, by
  name, on stderr — never rounded up to a pass. `deskpr update --check` and
  `deskpr edit --check` run the same LOCAL-gate subset each verb actually has before its own
  forge dependency (`update`'s trailer check reads the *existing* PR's body, `edit`'s
  trailer-immutability compare reads the *existing* PR's body and number — both live only on
  the forge) and name the rest as not checked rather than skipping them silently.
- `deskreply --dry-run` is a **rehearsal**, like `deskpost`'s: it now applies to the plain
  reply path too (it used to refuse outright without `--workpad`, leaving that path with no
  rehearsal at all). It runs every check a real reply runs — including the forge reads
  (own-PR / open / head-branch verification) — and stops immediately before the one posting
  call, exit 0, writing nothing.

Why `--check` is offline and `--dry-run` is not: `deskpr create` can only refuse or open a
PR — there is no live PR state to read a preview against — so every one of its gates is a
property of the flags, the branch and the text, decidable with no network at all. `deskpost`
and the plain `deskreply` path write onto an object that already exists (a PR), so their
rehearsal legitimately reads that object's live state first.

Why the App identity is load-bearing: a PR is authored by the `example-org` account, and
GitHub blocks an author from approving its own PR. Only a holder of the App private key can
post as the bot, and `deskpost` mints from that key alone — it **never** falls back to the
caller's `gh` token. So a worker cannot forge an approval, and the ready-flip's "the App
APPROVED at the current head" precondition cannot be satisfied by anyone but the App.

Constraints in code:

- **`review`** requires `--head` — the SHA the verdict was formed against, as the **FULL
  40- (or 64-) char lowercase hex** SHA (`gh pr view <N> --json headRefOid -q .headRefOid`).
  (64 is admitted because `isFullSHA` matches `deskkit`'s bodycheck definition of a git SHA;
  GitHub serves SHA-1 today, so 40 is what a caller normally passes.) An
  abbreviated or otherwise malformed value is a **usage error (exit 2, nothing audited)**
  naming the form, not a head mismatch (#214): a short SHA can never equal the resolved
  head, so without the form gate it surfaced as a "mismatch" between two SHAs differing
  only in length — which reads as *the branch moved, re-review it* when the fix is *pass
  the full SHA*. It then refuses (exit 5) if the PR's current head genuinely differs: a
  verdict must never land on unreviewed code. The review is submitted with
  `commit_id = head`, pinning it.
- **`security-review`** posts the **security** verdict — same arguments as
  `review`, same body checks, same `--head` assertion, same trust gate, budget, audit line
  and both idempotency guards (it is literally the same write path, `postVerdictReview`).
  What differs is the GitHub **event**, and that is the whole of the fix for
  #513/#438:
  - `--verdict pass` submits the **COMMENT event** → review state **`COMMENTED`**. It is a
    *review*, so it carries a `commit_id` that `ready`'s gate (e) can read and head-pin on.
    That `commit_id` is **caller-supplied** on `POST /pulls/{n}/reviews`, not server-derived
    — it is truthful because deskpost verifies it against the freshly-read live head before
    submitting (same assertion as `review`, above). And `COMMENTED` never enters GitHub's
    approval reduction, so the board is **not** flipped to APPROVED while correctness
    findings stand.
  - `--verdict fail` submits **REQUEST_CHANGES**, unchanged — a retraction stays as loud as
    GitHub can make it.

  The verb refuses (exit 5, no network) a body that is not a security body, and one whose
  `Security-Review:` line disagrees with `--verdict`.

  **Never post a clean security pass as a plain `comment`.** `ready` reads
  `GET /pulls/{n}/reviews` and nothing else — a comment-shaped pass is invisible to gate
  (e), so a risk-classed PR whose security lane legitimately passed could not be flipped
  through deskpost at all (five live artifacts on 2026-08-07, incl. #455). It
  failed CLOSED — a blocked flip, not an exposure — which is why it went unnoticed for as
  long as it did.
- **`ready`** re-verifies EVERY precondition in-tool immediately before flipping (it never
  trusts the caller): PR open+draft; the App's latest **correctness** verdict is APPROVED at
  the current head; CI green at that head; **no standing `Security-Review: fail` at the head
  (risk-classed or not)**; and — for a **risk-classed** PR — the App's **last** security
  verdict at the head is `Security-Review: pass` (#216). It also refuses while the
  description holds the change (see **Holding a change until another merges**). A PR is
  risk-classed when its repo is **PUBLIC** (unconditionally — the public-repo risk rule), when its repo's
  visibility is not stated in the compiled-in policy, when the changed-file list could not
  be read in full, or when any changed path (**including a rename's previous path**)
  matches one of that repo's path triggers. That reduction is
  order-sensitive on purpose: a `pass` later retracted by a `Security-Review: fail` at the
  same head is NOT green, and a body carrying both markers fails closed. **The two verdict
  lanes are reduced SEPARATELY** (#238): both kinds submit as the same GitHub event, so a
  single login+state reduction let a `Security-Review: pass` (an APPROVED) satisfy the
  correctness gate over a live correctness `request-changes` at the same head. A body whose
  kind cannot be read counts toward the CORRECTNESS lane only — never the security one.
  A security **pass** is counted only from a review whose state is **`APPROVED`** (the
  legacy `review --verdict approve` shape) or **`COMMENTED`** (what `security-review
  --verdict pass` posts) — an allow-list, so `PENDING` (an unsubmitted draft, which this
  endpoint serves to its own author) and `DISMISSED` grant nothing. A **fail** still counts
  from any state. It re-reads the head one
  last time immediately before the flip (TOCTOU) and refuses if it moved. `ready` only flips
  draft→ready; there is no un-ready, merge, close, edit, or label verb (C-7). Ready =
  "ready for HUMAN review"; the merge stays Ada's.
- **`comment` targets a PR *or* an issue** (#296). GitHub numbers issues and pull requests
  from ONE per-repo sequence, so `<number>` names exactly one object — deskpost resolves
  WHICH KIND against the API before posting (PR read first; a 404 there is re-resolved
  through the issues endpoint, whose `pull_request` sub-object is the documented
  discriminator). There is no `--issue` / `--pr` flag on purpose: a caller-declared kind is
  a second source of truth that can disagree with the remote, and the remote decides where
  the comment lands. Both kinds get the same repo gate, body checks, trust gate (with
  the one verify-gate card carve-out documented under **Trust gate** above), write
  budget, audit line and idempotency; the PR idempotency key is unchanged
  (`comment:<digest>` at the head), an issue keys on `comment:issue:<digest>` with no head.
  `--head` is **optional** here (an issue has no head at all) and **enforced when given**:
  the comment refuses (exit 5, nothing posted) if the PR head has moved since the comment
  was written, and the assertion runs BEFORE the idempotency read so a stale head can never
  be answered with a success-shaped no-op. Without it the tool stamps whichever head is live
  at POST time — on one review the reviewer examined one commit and a later one was
  recorded, because a merge landed mid-review; that one was a clean keep-current merge so
  the conclusions still held, but the tool guaranteed nothing (#513).
  `review`, `security-review` and `ready` stay PR-only and, given an issue number,
  **refuse (exit 5) naming `comment`** rather than reporting exit 6. That distinction is the second half of #296:
  6 means "the write may or may not have landed, verify before retrying", which is exactly
  what a lookup 404 rules out — and 6 charges the outward-write budget where a refusal does
  not. Until this landed the desk could not comment on an issue at all, so the register
  updates that are most of its outward writes went out through a raw `gh issue comment`,
  outside every control in this list. A non-404 failure from the PR read (403, 5xx,
  transport) is NEVER re-resolved — it says nothing about the kind, so it propagates
  unchanged rather than letting a permission failure be answered as "an issue".
- **A 403 is reported as a permission ANSWER, not a transient failure (#348 / #252).** Every
  App-token call names, on a 403, the permission that gates the endpoint (`statuses: read`
  for the legacy combined-status rollup, `checks: read` for check-runs, `pull_requests:` /
  `issues:` for the rest) and the installation the token was minted for. Both CI grants are
  required, not one: `ready` reads **both** rollups and aborts on either, which is why
  #252's proposed partial fix — fall back to check-runs when combined-status 403s — could
  not have worked. The exit code is unchanged (6, fail-closed); what changed is that
  `returned HTTP 403` no longer reads like a network blip. It read like one for ten days:
  22 × 403 on the status endpoint, 24 of 30 `ready` invocations lost to exit 6, and every
  one of those flips re-run through a raw `gh pr ready` that verifies nothing. A gate that
  fails closed into an ungated fallback is not failing closed, and the refusal now says so.
- **Bodies** are read from `--body-file` only (no stdin/inline), capped at 16 KiB, and run
  through deskkit's shared secret scan; there is no override flag.
- Every invocation runs the kill switch first (exit 3 when disabled), is rate-limited to
  10 real outward writes / tool / rolling hour and a 5-strike non-progress breaker (both
  exit 4), is idempotent (a repeat is a no-op), and
  audits exactly one line. Exit codes: `0` ok/noop · `3` disabled · `4` rate-limited · `5`
  refused · `6` unverifiable · `2` usage. The App token / PEM / body material is NEVER
  written to the audit log, stdout, or any file (the audit `detail` carries only counts,
  SHAs, and the refusal reason).
- **On exit 4, read the `retry-after:` in the message, sleep it ONCE, and attempt ONCE — or
  hand the artifact back to the desk. NEVER arm a poll loop.** Exit 4 now comes from one of
  two gates and the message says which: the **outward-write budget** (10 real writes per
  tool per rolling hour) or the **circuit breaker** (5 consecutive attempts that changed
  nothing — that is a loop, and retrying it without fixing the input is pointless). Neither
  gate is fed by its own refusals any more (#209), so a retry storm can no longer stall
  every other writer the way it did on 2026-07-24 and 2026-07-30 — but each retry still
  appends an audit line for nothing, and the budget is shared across concurrent writers of
  the same tool. On the breaker, the fix is the input: the refusal reason is in the audit
  `detail`.
- **Keep the original head on exit 4** (#197). Even if a diagnostic describes a manual
  head check, the review desk must use `deskpost`. If the head has moved, review the new
  commit before submitting a verdict. A verdict for the old commit can block changes
  already made or approve work nobody has reviewed.

### `deskpost finish` — post, confirm, release, in one command (#2437)

A reviewer's last acts were three commands: post the verdict, check that it landed, release
the dispatch claim. A reviewer that stopped after the first left a claim held on a change
nobody was reading. `finish` runs the three in order and stops at the first that does not
succeed.

```bash
deskpost finish review          <owner/repo> <pr> --verdict approve|request-changes --head <full sha> --body-file F --claim <claim key>
deskpost finish security-review <owner/repo> <pr> --verdict pass|fail              --head <full sha> --body-file F --claim <claim key>

# e.g.
deskpost finish review example-org/project 42 --verdict approve \
  --head 4c418b16e3b1a04f9c2d8e7b6a1f0c3d4e5f6a7b --body-file verdict.md --claim project--pr-42
# stdout, exactly one line:
# deskpost finish: review=<link or id> state=APPROVED head=4c418b16e3b1a04f9c2d8e7b6a1f0c3d4e5f6a7b claim=released
```

The arguments after `finish review` / `finish security-review` are that verb's own, parsed by
the same code, plus `--claim` — the claim key the review assignment names. Run the
command from the assigned review checkout and pass an absolute path for `--body-file`.

| Step | What runs | A stop here means |
|---|---|---|
| 1. post | the function `deskpost review` / `deskpost security-review` itself calls — one post path, so the same body checks, head pin, trust gate, identity, budget, audit row and refusals, with the same text and the same exit code | nothing was confirmed and the claim is still held. A refusal posted nothing. A failure after the write was sent (a server error answering the post, or a later part of the post step failing) may have left the verdict on the change; the verb's own message, printed above the stop line, says what failed |
| 2. confirm | the change's reviews are read back; one by the reviewer identity, at `--head`, in the state this verdict produces, of this verdict kind, with this body, must be there | exit 6 — the post step reported success but the verdict could not be read back; the claim is **not** released |
| 3. release | the dispatch claim named by `--claim` is released through the configured claim store (see [the dispatch-claim store](#the-dispatch-claim-store--resolveclaimstore)), and an audit row records how that went | non-zero — the verdict **is** posted and confirmed, the claim is **still held**; the message says both |

Every stop is one stderr line naming the step and what was and was not done. Nothing after
the failed step runs.

**Running the same command again does not post the verdict a second time** — from this
session or from another one. Before it posts, the post path looks in two places: this
machine's audit log, and the change's own reviews. A review by the reviewer identity, at
`--head`, in the state this verdict produces, of this verdict kind, whose body is this one,
means nothing is posted; `finish` then confirms that review and goes on to the release. The
bodies are compared as the caller wrote them: line ends normalised, the on-behalf-of lines
the tool adds to every body it posts removed from both sides, surrounding whitespace
trimmed. That second look is what covers a run whose log has no row for the first post — a
re-dispatched reviewer, or a post the forge accepted and then answered with an error. If the
change's reviews cannot be read, the post step refuses rather than post without looking. A
claim that is already gone is reported as `claim=already-released`, not as a failure.

One limit on that: a re-run whose **body file changed** between attempts is a different
verdict to this check and is posted, with a warning naming the review it landed next to.

**A re-run still does the merge-hold step.** On a forge with a merge-hold, a correctness
verdict has a second half after the post: an approve releases the change's hold at the head,
a request-changes re-arms it. A run can land the verdict and not complete that half. Either
the hold write fails, and the message names the half that landed; or the forge accepts the
post and its answer is lost, and the message is that error alone, with the hold step never
reached. Both exit non-zero. The run that then finds the verdict on the change posts nothing
and checks the hold against it before it may exit 0. On that path it **arms or confirms** the
hold and **never releases** one. This applies to `deskpost review` as it does to `finish
review`; the security lane's verdict has no hold step.

| The verdict found recorded | The hold reads | What the re-run does |
|---|---|---|
| request-changes, with no later approve or request-changes by the reviewer identity after it (a later security-lane verdict does not count) | armed, or resolved in any way | runs the hold step again — a re-arm, as after a post. Exit 0, audit row `ok` whose detail says the verdict was not posted again |
| request-changes, with such a later verdict after it | armed | no write. Exit 0 |
| request-changes, with such a later verdict after it | released at this head, or resolved with no head named | no write. Exit 6, naming the later review: this run cannot tell which of the two the hold should follow |
| approve | released at this head by the reviewer identity | no write. Exit 0 |
| approve | still up, resolved with no head named, or resolved by another account | no release is sent. Exit 6, saying so |
| either | resolved at a head other than this one | re-armed, whatever the verdict. A request-changes then exits 0; an approve exits 6, because the release it needs was not at this head and this path does not send one |
| either | unreadable, or the change has no hold thread | no write. Exit 6 |

A re-arm on this path is an outward write with no post before it, so it first passes the two
gates the post passes (the trust gate and the public-repo gate), and `--dry-run` sends none.
A non-zero exit here stops `finish` at step 1, with the claim held. A hold that an approving
run failed to release is not released by running the same command again: post the approve
again with a body that says the release is being retried (a body that differs is posted as a
new review, and its hold step releases). On a forge with no merge-hold the step does not
apply and none of this runs.

- **Why the claim is released last.** The post step validates the reviewer's dispatch stamp,
  and that stamp stops counting once the review claim is released. Releasing first would make
  the tool refuse its own verdict.
- **`--claim` is checked before anything is written, twice.** It must be a review-dispatch
  claim key of this change (`<short label>--pr-<N>`, optionally followed by `--<segment>`
  parts); any other value — another change's key, another repository's, a ref path — is an
  argument error (exit 2) and nothing is posted. And it must be **this lane's** key: `finish
  security-review` takes only a key with a `security` segment after `--pr-<N>`, `finish
  review` only a key without one. The review dispatch packet reads the lane it lays out from
  the same function. So the release can only address this change's review claim, and one
  lane's finish cannot release a claim named for the other lane.
- **The lane tie is by claim-key naming, and only that.** Whoever dispatches a review picks
  its key, and no record behind the key states a lane. A security review dispatched under a
  key with no `security` segment would be accepted by `finish review` and refused by `finish
  security-review`. The check does not prove which lane a key was dispatched for.
- **Only the finishing run can release its review lease.** Review dispatch records a
  unique dispatch ref in the review checkout and the acquiring desk in its dispatch receipt. The Go claim
  tool places that ref on the lease at acquisition and preserves it across progress. After
  confirming the verdict, finish reads the holder and run and deletes only the exact
  revision it observed. A successor from the same desk has its own dispatch ref.
- An absent claim returns `already-released`. An unreadable or changed lease stays held.
  If the checkout, dispatch receipt, or claim lacks run evidence (including a claim acquired by an older
  tool or a legacy shell script), the verdict stands and the dispatching desk retains
  cleanup responsibility. A transient failure can be retried from the original checkout.
- **Two audit rows on a full run.** The first is the post step's, as for the plain verdict
  verbs. The confirm is a read and writes none. The second is the release step's, verb
  `finish:release`: `ok` when the claim was released, `noop` when it was already gone, and
  the failure's own result when the release failed, each naming the claim key. The release is
  not held back by the write budget (the verdict is already posted); a release that was sent
  counts toward that budget afterwards. A stop at step 1 or 2 writes no release row.
- **`--dry-run`** rehearses step 1 only: exit 0, nothing posted, read back or released, and no
  result line. `--wait` and `--explain` act on step 1 as they do on the plain verbs.
- **The result line's `review=`** is the forge's own link to the review when the listing
  carries one, otherwise `<owner/repo>#<pr>/review-<id>`. The tool never builds a link.
- With the legacy forge-ref store, finish reads the annotated claim and sends a
  conditional Git deletion under the reviewer identity. A receiver refusal or an
  unreadable ref leaves the verdict posted and the release unconfirmed.

### Verdict format (the machine-checkable review body)

Review bodies (`deskpost review`) must carry, in addition to the size cap + secret scan:

1. at least one Markdown **H2 heading** (`## …`), and
2. a **verdict line** — one of:
   - `Verdict: approve` or `Verdict: request-changes` (the correctness verdict), or
   - `Security-Review: pass` or `Security-Review: fail` (the security verdict).

The security-review body follows the security-review spec verbatim: it starts with a `## Security
review` heading and carries the literal line `Security-Review: pass` or
`Security-Review: fail`. **Post it with `deskpost security-review --verdict pass|fail`**,
not with `review` — the pass shape is a COMMENT-event review (see the verb list above).
`deskpost review --verdict approve` with a security body still works and is still read at
the gate, so historical artifacts keep counting; it is the legacy shape, and it flips the
board's review state to APPROVED, which is what `security-review` exists to avoid.
`deskpost ready` and `deskboard`
each reduce the App's security verdicts **at the current head** in submission order and take
the LAST one per author: `pass` satisfies the #216 gate, `fail` retracts an earlier `pass`,
a review carrying neither marker changes nothing, and a body carrying BOTH is ambiguous and
counts as `fail`. Absence of any verdict at head is never a pass.

**Write the verdict line BARE — emphasis around it is not the format.** `**Security-Review:
pass**` is what verdicts were written as in good faith before #219 anchored the parse, and
an anchored regexp does not match one; the gate then reported "no security verdict at head"
on PRs that had one, and could not see a `**Security-Review: fail**` RETRACTION at all
(#232). The **write** gate refuses an emphasised line (exit 5), so today's artifacts stay
canonical. The **read** path unwraps a **surrounding** run of `*`, `_` or backticks before
matching — purely so the historical bodies remain legible. It is a compatibility shim, not
a second accepted format, and it is deliberately STRUCTURAL rather than a delete-everywhere
strip, because deleting `*` also deletes a Markdown bullet's `*` and turns a list item into
a verdict. What is unwrapped is a run of emphasis characters at the very start or end of the
trimmed line and **immediately adjacent to the marker text** — so `**Security-Review: pass**`
reads, while `* Security-Review: pass` (a star bullet), `- Security-Review: pass`, a quoted
(`> `), table-cell or mid-sentence marker, and a marker with emphasis spliced *inside* a word
(`Security-Rev*iew: pass`) all still are not verdicts. Lines inside a fenced code block, and
the fence delimiter lines themselves, are not verdicts either — **on the PASS path only**. A
`fail` marker is read wherever it appears, including inside a fence: the two exclusions run
in the same direction (a documentation example never GRANTS a pass; a retraction is never
silently unread), which is the only pair of choices under which a fence cannot be used to
hide a verdict from the gate.

The marker reduction is **one shared reader, not two separate implementations**
(#408). It lives in `deskkit.HasSecurityReviewPass` /
`deskkit.HasSecurityReviewFail` (`tools/desk/internal/deskkit/verdictmarker.go`) —
deskkit, not deskpost's `bodycheck` package, because deskkit is the only tree both
deskpost's `cmd/deskpost/internal/bodycheck` (a Go "internal" package, importable only by
code rooted under `cmd/deskpost/...`) and `deskboard/board.go` (a sibling tree) can reach.
`bodycheck.HasSecurityReviewPass`/`Fail` delegate to the deskkit functions verbatim, and
`deskboard`'s `hasSecurityPassLine`/`hasSecurityFailLine` call the same deskkit functions
directly, so both surfaces classify a body on the identical, emphasis-tolerant,
case-insensitive, fence-aware reading — including an emphasised retraction like
`**Security-Review: fail**`, which board.go's prior hand-rolled exact-match compare could
not see. The risk-CLASSIFICATION was already shared (`deskkit.RiskPathTriggered`); the
marker reduction now is too. The authoritative gate is still deskpost's `ready`, which
re-verifies in-tool immediately before the flip — `deskboard` is advisory, but it now
states the correct reason.

**Exactly ONE verdict kind per body, and the kind is part of the idempotency key** (#220).
The two lines name the two *different* artifacts a risk-classed PR requires at one head,
and in the all-clear case both used to post as `--verdict approve` — so the flag alone does
not identify the write. The audit/idempotency verb is `review:<kind>:<flag>`
(`review:security:pass` vs `review:correctness:approve`); keyed on the flag alone, the
second verdict to arrive was matched as a repeat of the first and dropped as a silent
"idempotent no-op", leaving the gate with one artifact where it requires two. A body
carrying BOTH lines is **refused** at post time (exit 5, no network) rather than guessed
at; to reference the other lane's verdict in prose, quote it (`> Security-Review: pass`).
The two rules compose in the safe direction: #220 stops such a body being *written*, and
#216's read-side reduction above still counts any that already exist as `fail`.
Git SHAs (exactly 40- or 64-char lowercase hex) pass the secret scan — the methodology
quotes them constantly. **`file:line` references pass too**
(`tools/desk/internal/deskkit/bodycheck.go:45`), absolute or repo-relative, as do Go module
paths and pasted `go test` output. Findings are *mandated* to cite their evidence that way,
and the scanner used to refuse any path run ≥32 chars that was not rooted under a mac-home
prefix — so the denser and better-evidenced a verdict was, the more certainly it was
refused, and each refusal then spent outward-write budget (#209, #1255). What still
refuses is opaque material between slashes: a token whose segments are not word-shaped is
not a path, whatever its punctuation. Plain comments (`deskpost comment`) get the size cap
+ secret scan only; they carry no verdict schema. Brief 06 wires the loop skills to this
format.

## deskwt — worktree lifecycle: add / remove / prune (brief 05)

`cmd/deskwt` makes the isolate-first rule (CLAUDE.md "Parallel sessions & worktrees") the
path of least resistance, and makes cleanup safe by construction. Every verb acts ONLY on
paths that RESOLVE under the sanctioned temporary-root prefix or
`<repo-root>/.claude/worktrees/`, refuses the shared checkout by IDENTITY (git-common-dir's
parent), and there is **no `--force` flag anywhere**. It is a local-only verb class: it
takes the C-5 audit line and the C-6 kill switch but NOT the outward-write rate limit.

```bash
deskwt add <name> [--branch B] [--base origin/main] [--upstream refs/remotes/REMOTE/BRANCH] [--role R] [--lock-session <id>] [--adopt-run <key>]   # create tracker-<name> on a tracking branch
deskwt remove <path> [--claim-repo <owner/name>]       # remove ONE proven-safe worktree
deskwt prune [--repo <path>] [--interval <dur>] [--min-idle 1h]   # bulk-reduce stale worktrees, safely
deskwt prune --reclaim-stale-locks [--lock-ttl 24h]    # …and retire locks whose session is gone
deskwt prune --reap-dead-sessions [--dry-run]          # …and reap the worktrees no live session owns
deskwt prune --branches-only                           # …or run ONLY the local-branch GC (see Step C)
deskwt prune --no-branches                             # …or skip the branch GC for one sweep
deskwt prune --no-cache                                # …or skip the cell-cache pressure pass (Step D)
deskwt role-init <role> [--repo-root <checkout>] [--session <s>] [--no-fetch]   # a desk role's own locked worktree
deskwt role-clean <role> [--repo-root <checkout>] [--session <s>]              # …and its teardown
deskwt wire-role <path> --role <role>                  # give an existing linked worktree a role App's identity and transport
deskwt stranded [--repo <path>]                        # read-only: out-of-prefix, ownerless-locked trees and how to clear them
```

`deskwt` generates its help with Cobra: `deskwt --help`, `deskwt <verb> --help` and
`deskwt help maintain objects` print to stdout, exit 0, before any configuration, roster,
credential or network read, lock or child process. Every flag above keeps its spelling,
default and single-dash form. A usage error (unknown verb or flag, bad value, wrong number
of positionals) now exits 2 before the kill switch and writes no audit row; domain refusals
keep exit 5. Every verb also accepts the eight shared persistent `--perf-*` attribution
flags, which fall back to `ASSAY_PERF_*` (and `DESK_LOOP`) when unset. The
[compatibility page](../../docs/deskwt-cli-compat.md) pins the baseline
inventory and lists every observable change.

- **`role-init`** is the isolate-first step every desk role takes before `deskboot`: from a
  FRESHLY FETCHED `origin/main` of the checkout it is pointed at (`--repo-root <checkout>`, else
  the cwd) it creates the session-scoped worktree `tracker-<loop>-<session>` under the
  sanctioned prefix on branch `<loop>/<session>` tracking `origin/main`, LOCKS it, stamps the
  role's App commit identity worktree-scoped (never the shared `user.*`), and prints the
  worktree's ABSOLUTE path as its last stdout line — the launcher contract,
  `cd "$(deskwt role-init <role> --repo-root <checkout>)"`. `<role>` is EVERY role `desktoken`
  mints (`desk`, `worker`, `reviewer`, `verifier`, `issue-loop`, `intake-loop`), spelled as that
  token role OR as the loop name `deskboot` boots (`the-desk`, `worker-desk`, `review-desk`,
  `verify-desk`, `intake-desk`), positionally or as `--role`; a spelling in neither vocabulary
  refuses (exit 5) naming both. An existing valid worktree is reused (idempotent); a stray or
  foreign-repo path is refused, never clobbered; a fetch that cannot run is could-not-check
  (exit 6) — `--no-fetch` is the explicit opt-out, never the default. Before the first network
  fetch, the requested role's credential is refreshed and supplied through a command-scoped,
  host-scoped helper, replacing inherited helpers without editing the source checkout.
  HTTPS origins must omit embedded credentials. SSH origins (including configured host aliases)
  use the same derived HTTPS App endpoint as worktree provisioning. As with Git fetch, the first
  origin URL selects the destination; additional URLs do not block local or network initialization.
  The fetch isolates its home directory, suppresses inherited HTTP authentication and redirects,
  and retains effective TLS/proxy settings. Source checkout configuration is unchanged.
  An installed `deskwt` initialization failure stops `cellctl` and reports its diagnostic;
  only a missing tool or explicit `CELLCTL_DESKWT=0` selects the legacy fallback.
  The shared checkout's index
  and `user.*` config are untouched; its only writes are enabling `extensions.worktreeConfig`
  (once) and the new branch's own tracking section. `deskboot`'s shared-checkout refusal prints
  this command verbatim (with the loop name it was given and the absolute `--repo-root`), plus
  `cellctl desk <cell> <role>` when `cellctl` is on PATH.

- **`add`** creates `tracker-<name>` on a new tracking branch, under the sanctioned prefix
  that is PORTABLE on the host OS: `tracker-<name>` beneath `/private/tmp` on POSIX, and
  `<repo-root>/.claude/worktrees/tracker-<name>` on Windows (`role-init` follows the same rule
  for its session-scoped worktree). Both prefixes are already in the allowlist above; the OS
  only decides WHICH one is targeted, never widening it. `/private/tmp` is not a usable
  absolute path on native Windows — it resolves to a drive-rooted `\private\tmp\…` that fails
  the sanctioned-prefix check, so no desk worktree could be created and `deskboot` refused the
  shared checkout (#656) — whereas the `.claude/worktrees/` prefix lives inside the repo
  and is drive-correct everywhere. When a local branch of that
  name already exists in the shared refs store — a leftover from an abandoned dispatch — it is
  reclaimed only when proven empty (checked out in no worktree AND 0 commits ahead of its
  upstream-or-`--base`); a branch a live worktree holds, or one carrying unpushed commits, is
  refused (naming the worktree, or the count). A refusal over a branch another worktree holds
  also reports four checks on that one holder: **clean** (nothing uncommitted or untracked, no
  merge, cherry-pick, revert or rebase in progress), **head pushed** (`remove`'s upstream gate),
  **unlocked** (any lock counts) and **claim free** (the dispatch claim of the holder's recorded
  `assay.runKey` is released, or is the very key this resume holds). Only when all four pass
  does it print the one `deskwt remove <path>` line; otherwise it names each check that failed
  or could not be made (a worktree with no recorded run key has no claim to read) and offers
  nothing. The refusal and its exit code do not change, `add` removes and unlocks nothing,
  `remove` applies its own gates again, and none of the checks shows whether a process is still
  working in the directory. Outside a resume, the claim a dispatch holds for the same item
  reads as held. A worktree whose DIRECTORY is gone is listed
  `prunable` (a `rm -rf` without `git worktree remove`) and is **not** an owner for the holder
  question — the reclaim ignores it; the stale entry itself is `deskwt prune`'s to drop, not
  `add`'s (`add` acquires no second mutation). `add` also settles the new worktree's COMMIT
  IDENTITY so it never inherits the shared checkout's (#1490): with `--role R` (a token role
  or a loop name, folded exactly as `role-init` folds it) it stamps that role's App commit
  identity — the bot-USER-id noreply address, through the same shared resolver `role-init`
  uses — into the new worktree's own config, refusing (exit 5, before the worktree exists) a
  role with no roster identity; WITHOUT `--role` it CLEARS `user.name`/`user.email` at
  worktree scope (an empty value that shadows the shared config, which an `--unset` would
  fall through to), so a commit there fails closed until an identity is set rather than
  committing under an unrelated inherited one. The shared checkout's config is never touched
  either way; the identity (or the cleared state) is echoed to stderr, and stdout stays the
  bare worktree path. `--lock-session <id>` LOCKS the new worktree for a live session, with
  the reason `deskwt add live session (deskwt add session=<id>)`, so no prune arm removes it
  while that session works there. The lock is the LAST step, taken after every other step
  (including the `after_create` hook) has succeeded, and is read back from git before `add`
  reports success; if it cannot be taken or verified, the new worktree is rolled back and
  `add` fails. `<id>` must be a plain name (no `/`, no `..`). The reason carries role-init's
  `session=<id>` form, so `--reclaim-stale-locks` and `--reap-dead-sessions` retire the lock
  only once that session's roster beacon is stale. Without the flag `add` locks nothing, as
  before. `--adopt-run <run key>` (resume only; it requires `--upstream`) is how a rework
  dispatch reuses the home its earlier run left: instead of the never-clobbered or
  checked-out refusal, `add` prints that home as the new one when it carries the
  worktree-scoped `assay.runKey` the caller names, is registered and unlocked, is on
  `--branch` at exactly the pinned `--base`, and has an empty status including untracked
  files. `deskdispatch` passes the item's claim key, which it holds by then, so the earlier
  run is over. Nothing is deleted or reset; a home that fails any clause keeps the original
  refusal, which says which clause failed.

- **`remove`** refuses a dirty TRACKED tree, unpushed commits, a no-upstream branch, an
  unregistered path, or anything resolving outside the prefixes. It also refuses a tree that
  holds a **loose file** (see [Loose files](#loose-files-hold-a-worktree) below) and names it;
  there is no flag that skips this. It shares its tracked-clean check, its loose-file check and
  its delete+prune+verify step with `prune` (one implementation, no drift).
  A dispatched home (one recording `assay.runKey`) is judged by its dispatch claim, read in
  the repository the home records as `assay.claimRepo`: this checkout's origin, or, for a
  cross-repository verifier's home, its tracking repository at the address origin's URL gives
  with the owner/name replaced (same host, rewrite rules and credentials). Held or unreadable
  refuses; released leaves the decision to the gates above. A home recorded before claim
  namespaces were (no `assay.claimStore`) holds as could-not-check, and the refusal names the
  sanctioned path: `--claim-repo <owner/name>` states the repository its dispatch claimed in
  (a worker or review dispatch: this checkout's origin; a cross-repository verifier: its
  tracking repository). The flag must agree with any namespace the home records, and it
  relaxes no other gate.

- **`stranded`** is a READ-ONLY report on the trees no desk verb clears: a registered
  worktree OUTSIDE the sanctioned prefixes whose lock names no session (`remove` refuses it,
  `prune` keeps it as protected). It lists every such tree. A tree that is clean (no tracked
  change, no untracked or ignored file, no operation in progress) and whose HEAD is on a branch
  equal to its upstream is printed as `CLEAR`, with the `git worktree unlock` and
  `git worktree remove` commands a person runs; every other one is `KEEP` with the reason.
  Every row shows the lock reason, so a hold someone wrote by hand is seen before the unlock. It
  unlocks, removes and resets nothing, and widens no prefix. When such a tree holds the branch
  `add` was asked for, the held-branch refusal names it on a `Stranded holder:` line and points
  at this report; `prune --reap-dead-sessions --dry-run` states how many out-of-prefix trees
  it keeps before it lists them.

- **`prune`** exists because stale worktrees accumulate (the desk loops spawn one per worker
  and rarely remove them — ~1065 observed) until tooling breaks: the bash sandbox hits
  **E2BIG** (one deny-path per registered worktree) and the #742 writeguard mis-classifies
  top-level worktrees as the shared checkout. It runs these steps:
  1. **Step A (always safe):** `git worktree prune` — drops admin entries whose directories
     are already gone (pure bookkeeping, no working tree touched). Before it, as before every
     repo-wide prune in deskwt, the HEAD commit of such an entry, when it is on no branch, tag
     or remote, gets the ref `refs/assay/saved-worktrees/<commit>`. Nothing else in the entry
     is saved: its reflog with any commits that were reset away, its index, an interrupted
     rebase, merge or bisect, and the refs under `refs/worktree/`. No push or fetch touches these refs by default, the branch
     GC leaves them alone, and such a commit does not count as pushed. While there are any, the
     sweep prints one line with their number and the commands that list, take up and delete
     them. An entry whose commit cannot be saved (its history is damaged, or git cannot
     write the ref) stays, and nothing else waits for it: the sweep puts
     git's own lock on that entry, with a reason that starts with `deskwt:`, names it with the
     cause in a warning, counts it as held and locked-held, and prunes the others. The next
     prune that can save the commit takes the lock off and drops the entry. `remove` and
     `role-clean` do the same for the entries beside their own, and succeed. If the entry
     cannot be locked either, that prune does not run and nothing is deleted in that run
     (`remove` exits 6 with the tree whole, a sweep holds every candidate and goes on with the
     rest); only a full disk does not stop the deletes, since they make the room. A dry run
     gives the same counts, except that it cannot foresee a write that fails for a cause it
     cannot see in the files, such as a full disk, and that the branch GC still counts the branch
     of a worktree it would prune or remove as held. Limits: an entry whose HEAD file is empty or
     garbled names no commit and is dropped; a kill between the two steps of that lock leaves
     one without a reason, which only `git worktree unlock` takes off; git counts a folder it cannot reach
     as gone, so a worktree on an unmounted disk or below an unreadable folder is pruned too
     unless it is locked (its HEAD commit is saved, its staged edits are not); and `deskmerge`
     runs a repo-wide `git worktree prune` of its own that saves nothing. Unconditional within the
     worktree arms: no flag turns it on or off there. (`--branches-only` runs the branch GC
     alone, skipping every worktree arm including this one.)
  2. **Step A1 (always safe):** the **stale-registration sweep** — handles admin entries
     whose worktree directory still EXISTS but whose `.git` gitdir file is GONE (a partial
     delete). `git worktree remove` refuses the shape ("validation failed … does not
     exist") and a lock makes `git worktree prune` keep it forever, so without this pass
     the registration is immortal: it still counts as a branch holder, and every content
     gate in Step B fails closed on it sweep after sweep. Clearing deletes the admin dir
     (`.git/worktrees/<id>/` — HEAD, index, reflog), so it happens only behind three
     gates: the **scope gates** every arm enforces (never the shared checkout, never the
     current worktree, never outside the sanctioned prefixes); a **content proof** read
     from the admin dir's HEAD — a valid branch target that positively resolves to a commit, or a
     detached commit on a branch, a tag or a remote-tracking ref (or saved as in Step A), else
     HELD (clearing would strand possibly-unpushed commits), and nothing else in the entry that
     would be lost ([below](#--reclaim-stale-locks--giving-the-lock-a-lifecycle)); a
     content-held husk is also excluded from the
     lock-reclaim pass so the post-reclaim prune cannot drop it; and the **lock rule** —
     the default sweep NEVER retires a lock, so a locked husk clears only when
     `--reclaim-stale-locks` has proven its lock stale this same sweep (git's own
     in-flight `"initializing"` add lock is never retired by any arm). A husk whose clear
     fails after its lock was reclaimed is re-locked with its original reason. If restoration
     fails, the sweep stops before later pruning and reports the failure, leaving the
     surviving registration for operator recovery. The directory is always left on disk, untouched.
  3. **Step A2 (opt-in, `--reclaim-stale-locks`):** the lock lifecycle — see below.
  4. **Step B (safe gate):** walk the registered worktrees under the sanctioned prefixes and
     remove — via the exact same safe primitive as `remove` — ONLY those it can prove safe:
     **not** the shared checkout, **not** the current worktree, **tracked-clean**, holding
     **no loose file** (see [Loose files](#loose-files-hold-a-worktree)), AND
     **fully merged into `origin/main`** (`git merge-base --is-ancestor HEAD origin/main`; a
     detached HEAD that is an ancestor also qualifies). The merge check is the
     **active-worker guard** — an UNMERGED branch (an open PR still in flight) is never an
     ancestor of `origin/main`, so it is LEFT untouched. A worktree whose HEAD **is** the
     `origin/main` tip (zero landed commits — the fresh-worktree case, and the shape a
     reclaim-by-detach leaves behind) must additionally be **old
     enough** to be no session's just-created workspace (the fresh-worktree safety window —
     `deskwt add` never locks what it creates, so a new pristine tree is otherwise
     indistinguishable from residue). Dirty / unpushed / unmerged / the
     current worktree / out-of-prefix are all LEFT and reported as skipped with a reason.
     Every unlocked candidate must ALSO pass the **activity gate**: a tree whose newest
     activity evidence is younger than `--min-idle` (default `1h`) is HELD with its age
     named (`active 12m ago (inside the 1h0m0s --min-idle window)`), whatever its content
     proves. The evidence is the newest mtime of the worktree root directory and of the
     files git rewrites as a session works there: the admin entry's `HEAD` (required),
     `index`, `logs/HEAD`, `ORIG_HEAD` and `FETCH_HEAD`. Evidence that cannot be read holds
     the tree as `unverifiable worktree activity`, never judges it idle. The gate applies to
     `--reap-dead-sessions` too. It is a recency check on what git writes, not proof of
     an absent session: a session that only reads or runs tests in a clean tree, with no
     git operation and no top-level file created or deleted, for longer than `--min-idle`
     is invisible to it; such a session locks its tree. `--min-idle` must be a positive duration: the gate can be
     tuned, not disabled, and `--branches-only` (which removes no worktree) refuses it. No
     `--force`. `--repo <path>` targets a repo without a session cwd (used by the multi-repo
     sweep script). Exit `0` ok/noop · `3` disabled · `5` refused · `6` unverifiable.
  5. **Step C (default ON — `--no-branches` skips it, `--branches-only` runs it alone):**
     the **local-branch GC**. Worktrees have this sweep and remote branches have the
     forge's delete-on-merge, but the LOCAL branch a finished worktree leaves behind has
     neither, and they accumulate without bound. Step C deletes a local branch ONLY when
     its content is provably on `refs/remotes/origin/main`: its tip is an ancestor of the
     mainline (a fresh, never-used handle is exactly this shape — tip == fork point), or
     every unique commit's **patch-id** is already in the mainline's history (the
     squash-merge case). A commit's patch-id is worked out once and kept in the user's
     cache directory, so a sweep diffs only commits no earlier sweep saw, however many
     branches there are. A kept patch-id can hold a branch but never deletes one: before a
     branch goes on a kept answer, its commits and the mainline commits they match are
     diffed again. Before any kept answer is used, git checks that no object of the mainline
     or the branches is missing; if one is, the sweep asks as if nothing were kept and says
     could-not-check where it cannot tell. That check does not read file contents, so a file
     object that is present but damaged can go unnoticed when no proof of this sweep needs it.
     What is kept is dropped when git's settings, its colours for a pager, the
     gitattributes or `.gitmodules` change, and in any case after a week. Two changes are not
     noticed, and can hold a landed branch until that week is over: another program behind the
     same `textconv` setting, and a `.gitattributes` inside a submodule or a worktree under
     `.claude/worktrees/`. Settings
     that no diff depends on (`branch.`, `remote.`, `url.`, `http.`, `credential.`, `user.`,
     `author.`, `committer.`, `assay.`) do not count. Nothing is kept with `diff.submodule`
     set to other than `short`, nor while `attr.tree`, `GIT_ATTR_SOURCE`,
     `GIT_REPLACE_REF_BASE`, `GIT_GRAFT_FILE` or `GIT_SHALLOW_FILE` is set: those name
     something that can change under the same name. Nor is anything kept when
     `core.attributesFile` has a form only git can resolve, such as the home of a named user (`~name`), or when
     another repository (not a submodule, and not under `.claude/worktrees/`) is nested in the
     checkout, because git reads its attributes too.
     Never collected: `main`/`master`, any branch checked out in any registered worktree,
     any branch with a merge commit ahead of the mainline (a patch-id proof cannot see
     merge-introduced content), any branch with unique patches, and any branch whose proof
     cannot be completed — an unreadable gate is not a passed one. The delete is a
     compare-and-delete against the proven sha (`git update-ref -d <ref> <sha>`), never a
     force verb. Several branches go in one ref transaction of the same form: git locks and
     checks them first, then which branches are checked out is read, then they are deleted.
     Live sweeps print per-class counts only; `--dry-run` prints the
     per-branch COLLECT plan and deletes nothing.
  6. **Step D (default ON — `--no-cache` skips it; `--cells-root` re-points it):** the
     **cell-cache pressure pass**. A cell's managed Go cache (see
     `docs/cellctl-go-cache.md`) is otherwise pressure-checked only at launch admission
     and dispatch, so a long-lived cell can sit over its byte budget — or the filesystem
     under its free-space floor — indefinitely. Each sweep discovers the marked cache
     roots under the cells root (`--cells-root`, then `$CELLS_ROOT`, then the compiled
     per-user default; a custom `CELL_GO_CACHE_ROOT` outside it is out of the sweep's
     sight) and runs the package's own `Check` against each root's last recorded policy,
     never a warm purge. Whole roots go only under pressure with no consumer record.
     Otherwise, under pressure or above the high-water mark (75% of the budget),
     `build/` entries are trimmed oldest first down to the low-water mark
     (`CELL_GO_CACHE_LOW_WATER_PERCENT`, default 60%), never touching one younger than
     the safety floor (`CELL_GO_CACHE_TRIM_MIN_AGE`, default 2h); active consumer
     records protect `mod/` and `gopath/`. A root whose owning directory the same sweep removed is reaped as an orphan,
     gated on its lease set re-read under its own lock at act time. The pass is silent
     when every cache is within policy; the summary gains a cache segment only when it
     reclaimed, reaped, or found pressure it could not clear.

A removal finishes or leaves the worktree whole and registered, in `prune`, `remove`,
`role-clean` and review retirement alike. Before anything is deleted, folders without write
permission (a Go module cache has them) are made writable; one that belongs to another user
stops the removal and is named, in a dry run too. The worktree is then renamed to a
`.deskwt-removing-*` folder at the top of the worktree folders and deleted there. If the delete
itself is cut off, that folder is what is left, and a later sweep names it for deletion by hand.
When that rename fails, as for a worktree on another file system, the folder is next to the
worktree instead, and a sweep does not find it inside a subfolder.
When the disk is too full even for the rename, the worktree is deleted where it is.

Every sweep prints one summary line with four counts — **pruned** (bookkeeping entries
dropped), **removed**, **held** (with **locked-held** broken out), and **locks-reclaimed** —
plus **stale-registrations-cleared** when the Step A1 pass cleared any (each cleared entry
also prints its own line — the registration is dropped, the directory left on disk) and,
when the branch GC ran, **branches-gc** (split into its **merged** and
**cherry-clean** proof classes) and **branches-held** — so an operator can tell a repo
that is draining from one that is stuck, and on which gate. The cache pass adds its counts
(**cache-checked** / **cache-reclaimed** / **cache-deferred** / **cache-orphans-reaped**)
only when it acted or found pressure it could not clear.

### Offline repository maintenance

Deleting finished branches and worktrees does not consolidate the object store.
Every ordinary prune invocation also attempts one bounded maintenance pass, coalesced
across linked worktrees by a lock and attempt/success stamps in their canonical common
Git directory. The default attempt interval is **24 hours** and the total inventory
plus task budget is **two minutes**. An overlapping coordinator or recent attempt
is reported as held, including failed attempts so a persistent late failure cannot
repeat expensive packing on every prune loop. `--no-maintenance` skips this pass; `--branches-only` continues
to run only branch cleanup. A maintenance failure prints `could-not-check` without
preventing the lifecycle sweep or desk boot.

Inspect before applying:

```sh
deskwt maintain objects --repo .                  # read-only inventory and plan
deskwt maintain objects --repo . --json           # full machine-readable inventory
deskwt maintain objects --repo . --apply          # apply if the shared cadence is due
deskwt maintain objects --apply --min-interval 48h --timeout 1m
```

The report includes ref namespace counts, registered worktree heads and locks,
dispatch claims, declared alternate object stores, effective reflog recovery settings, task
outcomes and before/after loose-object and pack counts/bytes. Inspection creates no
repository lock, stamp, config, scheduled job or pack. A preflight-approved attempt is stamped before mutation; successful apply separately
stamps only after every task and the final inventory complete; malformed, unreadable or future
state refuses maintenance rather than authorizing another pass.

The fixed offline tasks pack refs, write a reachable commit graph, pack at most 1,000
loose objects per pass, and consolidate small packs through Git's multi-pack index.
Incremental consolidation uses a positive selection threshold capped at 64 MiB;
the threshold selects input packs, rather than imposing an output-byte limit. One
packing thread, bounded delta memory, the time budget and a 500,000-object / 2 GiB
packed-store eligibility cap limit work. Registered worktree metadata is bounded
to 4,096 holders; pack-directory enumeration separately admits at most 4,096
entries, including junk. Metadata files use bounded regular-file reads. Stores above those
caps are reported as held for a separate maintenance window. Reference/shared clones
with declared alternates are also held: local object counts cannot bound traversal of
their borrowed history. Both inspection and apply report that hold without running tasks.
Providers with unknown reverse borrowers can still consolidate duplicate storage while
retaining every object ID. Process supervision kills and observes the entire
Unix process group or Windows job before releasing repository ownership. A crash or
unproven child cleanup leaves `assay-maintenance-active.json` in the common Git
directory; subsequent maintenance refuses. An operator must confirm all owned Git
children stopped before removing that custody marker. Its age alone never clears it.
A running coordinator holds the repository locks while its own marker and receipts are
on disk, so a second caller that finds them beside a held lock reports that owner as the
holder and does no work. With no lock holder, the same custody refuses as above.

These tasks retain **every object ID**, including unreachable objects that an
unregistered reference clone may still borrow. Git removes only duplicate loose
copies and packs whose objects are retained in other indexed packs. Maintenance
never runs GC, expires reflogs, prunes unreachable objects, rewrites history,
removes a worktree or deletes a branch/dispatch claim. Actual object reclamation
requires a separate borrower-aware operator procedure; compacting duplicates does
not reclaim all history retained for recovery.

Tool-owned merge fetches use unique `refs/deskmerge/tmp/` refs with ownership receipts.
Completed receipts may be recovered with compare-and-delete against their observed
object ID. One shared cleanup lock serializes receipt transitions with maintenance.
A producer can durably declare completion while that lock is busy; deletion waits
for a later pass. Pending child cleanup blocks all maintenance until operator
confirmation, even if the ref is already absent. More than 256 receipt-directory entries
refuses automatic maintenance because complete custody cannot be proved within
the inspection budget. Changed refs, worktree holders, active/incomplete receipts and legacy
unowned refs are held. No ref is deleted merely for being old. Dispatch claim
release remains exclusively owned by the claim protocol.
The producer's completion declaration ends consumption of its private nonce ref;
the holder check covers registered heads at that gate. This protocol does not
synchronize an external actor manually assigning a HEAD to that private ref
during cleanup. A detached checkout's object remains available because every
object ID is retained. A worktree on an unborn (fresh or orphan) branch holds no
object; an invalid branch name or unreadable branch stays held as could-not-check.
For temporary destinations, a reader reporting no ref is insufficient: cleanup
also proves filesystem absence before draining the receipt, including after a
failed compare-and-delete. Unreadable or malformed destinations retain custody.

Producer cleanup is best-effort: deskmerge answers from the base and head SHAs it
observed before completion, so a hook refusal or missing native `git hook list`
never changes its verdict. It warns on stderr naming the retained ref, and the
receipt stays. Recovery requires a durable producer completion declaration; if
that declaration failed, the warning preserves its error and maintenance holds the
incomplete receipt. A completed receipt is eligible for a later
`deskwt maintain objects --apply` pass.

Remote-tracking refresh stays a separate, explicit forge operation:

```sh
deskgit fetch --prune --as worker
deskwt maintain objects --apply
```

`deskgit` selects the role's sanctioned forge credentials and confines pruning to
its explicit `refs/heads/*:refs/remotes/origin/*` refspec. Maintenance never fetches,
prefetches or installs Git's default maintenance strategy. Ambient Git overrides,
global/system task config and credential helpers are excluded. Before creating a
maintenance lock and before every mutation, Git's effective global, repository and
worktree hook settings are inspected. Any configured reference-transaction hook
refuses maintenance; its configuration is preserved. Native `git hook list` is
required, and unsupported Git versions refuse before mutation. Repository config
includes, filtered repacks, partial clones and unreadable alternates refuse apply.
Managed publishing clones should copy their objects (`git clone --no-hardlinks`);
if a reference optimization is necessary, use `--reference … --dissociate` and prove
the resulting clone works with the provider unavailable before publishing.

### `--reclaim-stale-locks` — giving the lock a lifecycle

A locked worktree is always held: git refuses to deregister it, so deleting its directory
first would strand the registration (#264). But nothing ever *unlocks* one. A session locks
its worktree at boot (`role-init`, and the loop skills' cooperative
`git worktree lock --reason "<role> live session session=$CLAUDE_SESSION_ID"`) and then
simply ends — so a dead session's lock is **permanent**, the locked population grows
monotonically, and a lock on a worktree whose directory is already *gone* even keeps Step A
from dropping the dangling admin entry. Measured on a busy checkout: hundreds of registered
worktrees, dozens of them locked and prune-immune, some pointing at paths that no longer
exist.

`--reclaim-stale-locks` (default **OFF**) retires the locks it can prove stale. It is
deliberately weak:

- It only **unlocks**. It removes nothing. Every gate in Step B then runs on the unlocked
  worktree unchanged — dirty / unpushed / unmerged / fresh-at-tip are still LEFT — so a
  reclaim can never lose work.
- It leaves the lock on a worktree whose `.git` file or folder is gone, unless the entry holds
  nothing beyond a HEAD that is safe elsewhere, because the prune after the unlock would drop
  the entry. An unpushed HEAD, a commit that only the entry's reflog names, an interrupted
  rebase, merge or bisect, a ref under `refs/worktree/`, staged changes, a submodule's
  repository and any file it does not know all keep it. So does an entry it cannot read, and
  a path that two entries name. The sweep prints the reason and the way back: `git worktree
  repair`, after making the folder again if that is gone.
- It acts only on worktrees under the sanctioned prefixes; never the shared checkout, never
  the current worktree.
- It acts on **evidence**, in this order:
  1. **Session death (preferred).** The lock reason carries a `session=<id>` stamp; that id
     is looked up in the roster beacons the desk already keeps
     (`<StateDir()>/roster/<session>.json`, re-stamped with `updated` while the session
     lives). A beacon that stopped being re-stamped for an hour is positive
     evidence the session is gone. A beacon inside the window is positive evidence it is
     **alive**, and a live session's lock is held even past its TTL. **No** beacon is
     could-not-check: the roster read is the caller's own HOME's, the lock does not say which
     HOME its session uses, and some sessions write none. Such a lock is held until its beacon
     is found stale or `--lock-ttl` judges it, and the sweep says how many there are.
  2. **Age (`--lock-ttl`, default `0` = disabled).** Git keeps exactly one timestamp for a
     lock — the mtime of the `locked` file in the worktree's admin directory. Older than the
     TTL ⇒ stale. This is the fallback for locks that name no session, or one without a
     beacon here. `--lock-ttl` without
     `--reclaim-stale-locks` is **refused** rather than silently inert.
- Anything else is held: an unreadable roster, an unparseable beacon timestamp, a missing
  admin file. None of them are evidence of death, so none of them reclaim a lock.
- Every unlock prints the worktree, the lock reason it carried, and why it was judged stale.

### `--reap-dead-sessions` — clearing what a dead session left behind

Retiring the lock is not enough on its own. Once `--reclaim-stale-locks` has unlocked a dead
session's worktree, Step B's rules decide — and they require HEAD to be an ancestor of the
remote mainline. A session that died *with work in flight* was sitting on a branch behind an
open PR, which is by definition **not** an ancestor of the mainline, so Step B reads it as
active work and holds it. Forever. The same is true of the unlocked half of the population,
which Step B never distinguished from a live worker's tree in the first place.

That backlog is not merely untidy: git permits exactly **one worktree per branch**, so every
later resume or dispatch of such a branch fails at worktree-create, and the queue wedges on
the leftovers it produced.

Use `--reap-dead-sessions` on its own: combining it with `--reclaim-stale-locks`
is refused before any mutation. Reaping needs the original named lock as owner evidence
and already unlocks a worktree only after its safety checks pass.

`--reap-dead-sessions` (default **OFF**) answers a different question from Step B's. Not "has
this landed?" but "does anything LIVE still own this, and is deleting it lossless?" — two
independent gates, both of which must hold:

- **Ownership.** A lock naming a session is judged by the *same* `session=<id>` evidence
  `--reclaim-stale-locks` uses, so one definition of "that session is gone" governs both.
  A **live** session's lock holds its worktree unconditionally, past any TTL. A worktree with
  no lock at all is **unowned** — the lock is what a live session takes — and continues to the
  safety gate, which is then the only thing between it and removal.
- **Safety.** The tree must be clean and hold **no loose file** (see
  [Loose files](#loose-files-hold-a-worktree)), because this directory is its only copy —
  *and* HEAD must already be reachable from its own upstream, or
  (no upstream) from `refs/remotes/origin/main`. Detached review heads instead require
  a named session lock judged inactive and reachability from a remote-tracking ref,
  so a squash merge does not strand them while
  the fetched source branch still preserves their history. This detached proof also holds
  **ignored files**, which may contain evidence; their owner must finish evidence handoff
  and remove disposable output before retrying. No PR state is inferred. Once the source
  remote-tracking ref is gone, an otherwise unpreserved detached head remains held.
  Worktrees with submodules require separate preservation and remain held by this
  detached proof, including when the submodules are uninitialized.

The detached reap itself deletes no implementation branch. The default final branch-GC
pass can independently collect a squash-equivalent branch; add `--no-branches` to run
only the worktree arms.

On a reap it also deletes the **stale local branch**, when that branch is equal to or behind
its upstream, with the non-force `git branch -d` — whose own merged-into-upstream refusal is a
second, independent layer over the ancestry check the sweep already made. Without that, the
next `deskwt add --branch` collides on the leftover ref instead of on the worktree.

Anything that fails a gate is **listed with the reason that failed it** (dirty / loose files / unpushed /
no-upstream-and-not-on-main / could-not-check) and left alone — never silently skipped. Pair
it with `--dry-run` first: that prints the whole plan — path, session (or `unowned`),
`REAP`/`KEEP`, reason — for every registered worktree, including the ones the identity
refusals put out of reach, and changes nothing at all.

### Loose files hold a worktree

A file that is in no commit exists only in its worktree. Every arm that deletes a worktree
(plain `prune`, `--reap-dead-sessions`, `remove`, `role-clean`) runs one check for such files
after the cheaper gates, and again just before the delete. `role-clean` runs it once: it judges
and deletes in one step.

- **Any untracked file**, uncommitted change or nested Git repository keeps the tree. That
  includes a repository started in a directory that has tracked files, which git itself lists
  nowhere, and a file whose name differs from a tracked one only by case, unless it is a hard
  link to that tracked file: then it is the same file under a second name.
- **Any git-ignored file** keeps it too, whichever ignore file names it, unless every ignored
  entry is on this closed list:

  | Entry | Where | What it may hold |
  |---|---|---|
  | `node_modules/` | any depth | anything a package manager put there. A file directly inside it that is not the package manager's own state file keeps the tree, and so does a dotenv file at any depth (`.env`, `.env.local`, `.envrc`, `prod.env`; not `.env.example`); any other file inside a package counts as that package's |
  | `__pycache__/` | any depth | compiled `*.pyc` files only; a `.DS_Store` beside them keeps the tree |
  | `tools/desk/dist/`, `deskd/dist/` | those exact paths | executables only (by the file's header), each named after a directory of the `cmd/` beside it (`deskwt`, `deskwt.exe`) |

  `build`, `dist`, `bin`, `target`, `.venv` and the like are **not** on the list as names: a
  person may keep hand-made files there. A listed directory keeps the tree when it is a symlink
  or contains a Git repository. An empty ignored directory loses nothing and does not count.
- **What git status hides** keeps it: a submodule directory with anything in it but its `.git` file
  (push its commits and copy out any other file, then run `git submodule deinit` on it in that
  worktree; deleting the directory reads as an edit),
  an edited file marked assume-unchanged or skip-worktree, and a file that is staged while
  `git status` calls the tree clean. Git notes in the index which tree each folder had when it was
  last compared, and looks no further where that is HEAD's. GitPython stages a file and leaves the
  old note, so git does not see it; `git reset --hard` does not either, and leaves it staged. The
  check compares the entries of the index themselves. `git add` on the named file puts the note
  right. The other way round, a note that has HEAD's tree but a wrong number of files can make git
  list changes where there are none: a dry run may then say the tree would be removed, and the live
  run keeps it.
- **An inventory that fails, warns or is cut short** keeps it, as `could-not-check`.
  So does an index with a wrong checksum, which git itself does not look at. Zeros in its place, as
  `index.skipHash` writes them, are no fault.
  `status.showUntrackedFiles`, `core.fsmonitor` and `core.untrackedCache` cannot hide a file,
  nor `core.ignorecase` a file, nor `core.trustctime` or `core.checkStat` an edit.
- **A worktree whose own configuration could name a program** keeps it, unread. `git status` runs
  the clean filter its configuration names, and `config.worktree` is written by whoever worked
  there, so no `git status` is started in a tree whose `config.worktree` sets anything but keys known to
  be harmless to a local read: identity (`user.*`, `author.*`, `committer.*` names and emails),
  `assay.*`, `credential.*` helpers and user names, `remote.<name>.url`, `pushurl` and `fetch`,
  the sparse-checkout switches, `extensions.worktreeConfig`, `core.bare`, `core.worktree`,
  `status.showUntrackedFiles` and `codex.localEnvironmentConfigPath`. The remote and credential
  keys are harmless because these reads are denied every protocol: they never use the network, in
  a partial clone either. The reason names the key. `git worktree add` copies the
  `config.worktree` of the checkout it runs in, so an unlisted key set there is in every worktree
  cut from it and holds each of them until it is unset in that worktree. Git is never let into a
  submodule, whose own configuration could name a program too, nor through a `.git` file or an
  admin directory that leads to another repository: those links must name this repository's own
  registry entry and common directory, by file identity, and git is then given the directories
  that were checked instead of following the links itself. This repository means the one the
  command was started in. Started inside the worktree it is to delete, `remove` and `role-clean`
  know the repository only from that worktree's own links, and a redirected worktree is then an
  ordinary one of the repository it names. They refuse if that repository's configuration names a
  filter, which git would run, and say to start from the main checkout; the other checks are made
  against that repository. Programs from the shared repository, user and system
  configuration are the desk's own and are not covered.

The reason names up to five paths of each kind and a count, never content, and is the same in a
live sweep and under `--dry-run`. To let a worktree go, commit or copy out what should be kept
and delete the named paths (a submodule is deinitialised instead); no flag skips the check.
A merged worktree at main's tip follows the same rule: one that holds only entries of the list
above is removed once it is past the fresh-worktree window. A file created while the final delete is
already running is still lost.

### Offline repository indexes — `deskwt maintain`

```bash
deskwt maintain --repo .          # JSON inventory + read-only plan
deskwt maintain --repo . --apply  # bounded offline index maintenance
```

The plan reports ref namespace counts, registered/locked worktree counts, native
`count-objects -v` output (local object/pack counts and any reported alternate
paths, not object counts for those stores), and configured reflog retention
overrides. An empty override string means Git's defaults apply. Apply emits before/after
inventories and runs exactly two native builtins: `pack-refs --all`, then a reachable,
split commit-graph write with no new Bloom filters. Ref values, working files and
recovery history are preserved. The plan writes nothing in the repository; the standard
desk audit record still records the invocation.

All linked worktrees and roles coordinate through one kernel advisory lock in the
resolved common Git directory, independent of their `HOME`. Attempts, including failed
or interrupted attempts, are coalesced for six hours by default (`--min-interval`, minimum
one hour). A held or recent attempt reports `held` or `recent` without repeating inventory
or work. Each invocation has a 30-second total command budget (`--timeout`, one second to
five minutes). The lock is kernel-released on exit; its file must never be unlinked during
operation. Unreadable/corrupt timestamps fail closed and require operator inspection.
Apply also owns the shared temporary-ref lock and records durable child custody before
launching either index task. Process supervision owns the Unix group or Windows job;
a coordinator crash or uncertain cleanup leaves the shared active marker and holds both
maintenance modes until an operator confirms all owned Git children stopped. While the
owning coordinator is still running and holds its lock, another caller, including a plan,
reports `held` instead. Native Git lockfiles are never automatically removed.

This is an explicit command for the repository supervisor to invoke; it does not install
a scheduler or add work to every agent boot. It disables lazy fetching and all network
protocols for its Git children, ignores ambient `GIT_*` redirects, and never invokes
configured maintenance strategies, prefetch, full GC, reflog expiry or object deletion.
Object reclamation is explicitly **held**: a source repository cannot enumerate every
external clone borrowing its objects. Even an empty alternates list does not prove there
are no borrowers. For bounded consolidation that retains every object ID, use `deskwt maintain objects`.
A managed borrower registry and object deletion remain separate work. Branch/worktree retirement stays in `deskwt prune`, claims in their
claim protocol, and remote-tracking refresh in the sanctioned transport.

Maintenance requires native `git hook list` support. Before the attempt stamp and again
before each index task, it inventories the relevant ref-transaction event using Git's
effective configuration. Any listed entry holds maintenance; hooks and their configuration
are preserved. Unrelated events do not hold it. Disabled entries are conservatively held
because Git's display can be ambiguous with configured names. Unsupported inventory,
missing or unreadable hook directories, broken hook paths, and unexpected output fail closed.
Directory inspection requires a directory during the open operation; special-file paths
fail closed. On Windows, only drive-rooted paths are supported; other namespaces fail
closed. This removes the demonstrated blocking-open case, but native command deadlines
do not impose a hard bound on arbitrary filesystem latency.
The common-directory lock coordinates maintenance callers, not external configuration
editors: configuration must remain stable during a run. Rechecks narrow the race window
but do not provide an atomic security boundary against concurrent configuration changes.

The targeted regression audit is reproducible with
`go -C tools/desk run ./cmd/muhar -j 2 -spec cmd/deskwt/maintenance-mutations.json`.
It requires local loopback for the HTTP transport-denial fixture and symlink support for
the no-follow fixture. A green baseline and a caught read-only-plan control gate the committed
mutations: locking, cadence, environment isolation, unreadable inventory and command warnings, valid stash refs, symlink refusal,
command budget, transport denial, and recovery/borrowed-object preservation. Read the
per-mutation verdicts; a healthy harness exit alone does not mean every mutation was caught.

### The prune loop — one command, two supervisors

The **periodic** prune mechanism is the portable ticking mode, identical on the mac and in
a k8s desk pod:

```bash
deskwt prune --interval 30m     # sweep, sleep 30m, sweep, … forever
```

`--interval` (Go `time.ParseDuration`, e.g. `30m`) loops the same safe sweep, logs one
summary line per tick (timestamp + counts) to **stdout** (captured by pod logs), re-checks
the C-6 kill switch / STOP flags between ticks (clean exit 3 on STOP/DISABLED), and exits 0
on SIGTERM/SIGINT for a clean shutdown. No external scheduler is involved — the loop travels
with whatever runs it. Only the **supervisor** differs by environment:

- **k8s desk pod:** run `deskwt prune --interval 30m` as a sidecar / in the pod supervisor;
  the pod's `restartPolicy` keeps it alive.
- **local mac:** the `launchd` agent `scripts/launchd/<reverse-dns-label>.deskwt-prune.plist`
  (`RunAtLoad` + `KeepAlive`) keeps the same command running across login and crash.
  **Installing/loading it is Ada's act** (a machine action — like `sudo make desk-install`);
  no agent loads it. Install steps: `scripts/launchd/README.md`.

Each desk **loop skill** (the-desk, worker-desk, review-desk, verify-desk, issue-loop)
also runs a one-shot `deskwt prune` at boot so a session starts on a pruned workspace; the
`--interval` supervisor is the steady-state timer. For a manual sweep across all sibling
repos, `scripts/deskwt-prune-all.sh` invokes `deskwt prune --repo <path>` per existing repo
(one-shot; safe with no session active).

### The prune singleton — N windows booting together run ONE sweep

Because every desk loop runs a one-shot prune at boot, N windows starting inside a minute
used to run N identical full sweeps over the same repository at once. The singleton makes
that one sweep. It is two mechanisms over one stamp file under `~/.config/assay/prune/`
(never inside the target repository, so `--dry-run` can promise it writes nothing there).
The stamp is keyed on the repository's shared git common directory, so sweeps started from
the shared checkout and from any of its worktrees contend for the same singleton:

- **A non-blocking exclusive advisory lock.** A sweep that cannot take it prints
  `deskwt prune: held by pid <pid>, running <age> — skipping this sweep`, exits **0** (a
  held sweep is a clean no-op, not a failure), and removes nothing. The kernel releases an
  advisory lock when its holder exits — however it exits — so there is no liveness question
  to answer and nothing to time out. The lock cannot be disabled; there is no `--force`.
- **A recency debounce, `--singleton-ttl` (default `10m`).** A sweep that takes the lock and
  finds one COMPLETED less than the TTL ago skips with `swept <age> ago`. `--singleton-ttl 0`
  or `--no-singleton` disables the debounce only — both still take the lock. A sweep started
  by the SAME process as the recorded one is never debounced (an operator re-running after a
  change, or the `--interval` supervisor's next tick, whose cadence the operator already set).

The lock fails **closed** and the TTL fails **open**, deliberately. A stamp that is missing,
truncated, not JSON, of an unknown schema, or carrying a future timestamp is treated as no
stamp and the sweep PROCEEDS — so a corrupt or abandoned stamp can delay one sweep by at
most the TTL and can never wedge prune. The `--interval` supervisor takes and releases the
singleton **per tick**, never for its lifetime, so it cannot lock out a boot-time or manual
sweep.

### `--dry-run` is read-only

`deskwt prune --dry-run` writes nothing, anywhere: it uses git's own `worktree prune
--dry-run` for the bookkeeping count, reports the locks `--reclaim-stale-locks` would
retire without unlocking any of them, deletes no worktree, and writes no singleton stamp.
It reads the patch-ids that earlier sweeps kept and keeps none of its own, so a dry run on a
machine where no live sweep has run yet works every one of them out again.
Two things are written all the same, neither about the repository and both in the config home:
the audit row below, and, on a run that prints the whole roster block, the digest in
`config-echo.state` (see the config echo above), as every desk tool does.
It still REPORTS everything a real sweep would do, and words it as a plan: the summary
line leads with `deskwt prune --dry-run:` and reads "would remove 3 merged+clean
worktrees", "locks-would-reclaim", "dead-session-would-reap",
"stale-registrations-would-clear", "verify-parents-would-remove", `review_would_retire=`
and "branches-gc-would-collect", never the performed-act form a real sweep prints. Holds
read the same in both modes. A dry run deletes no branch, so its line carries no
`branches-deleted` count. Its audit row records result `dryrun` and a detail that starts
`dry-run:`, so a rehearsal never reads as a sweep that removed worktrees.

### Finished review checkouts

Review dispatch supplies `deskpost finish` with `--review-home` and `--dispatch-ref`.
After reading back the verdict and its body at the reviewed commit, finish records the
handoff in the checkout's Git administration directory before releasing the claim.
The parent runs the emitted `deskwt review-exited <checkout> <dispatch-ref>` from the
checkout base, the repository the checkout was cut from, after the reviewer exits and its
supporting evidence is saved outside the checkout.

Retirement checks the registered checkout, dispatch attempt, detached checkout commit,
claim release, lock, activity window (the prune `--min-idle` window, 60 minutes by
default, so a fresh exit usually queues) and local files, including ignored evidence.
The checkout's per-worktree `config.worktree` can be written by the reviewer, so
retirement holds the checkout unless every key in that file is either data-only
(`user.name`, `user.email` and `assay.*`) or part of the role transport `deskwt add --role`
wrote, with exactly the values it wrote for a checkout cut from this checkout base:
`credential.helper` reset to one empty value and, for a network origin,
`remote.origin.url` and `remote.origin.pushurl` reset and set to the base's
`https://<host>:443/<repo>.git`, plus the single App helper under
`credential.https://<host>.helper`. That helper's credential file is resolved at
provisioning, so retirement checks only that the value is the fixed helper command for
the role username and one absolute file path. One inherited form is also accepted: the same
key spelled with the default port, `credential.https://<host>:443.helper`, holding one empty
value and then exactly the helper found under the port-less key. `git worktree add` copies the
`config.worktree` of the worktree it is run in, so a home that carries that pair passes it to
every checkout cut from it. Any other value, a second value, or a key
such as `core.fsmonitor`, `core.sshCommand`, `core.attributesFile`, a `filter.<driver>`
program or `include.path` keeps the checkout until the file is corrected. Just before
the removal, retirement moves `config.worktree` aside in the administration directory,
checks the moved copy again, and puts it back if that check or the removal fails. Its Git
reads also pin `core.fsmonitor` off. Programs from the shared repository, user and system
configuration, such as a filter driver a tracked `.gitattributes` names, are the desk's
own and are not covered by this hold. The checkout commit must be reachable from a remote-tracking ref or still
advertised as the confirmed PR head by the PR's repository, the one the claim was read
in, which can differ from the checkout base's origin. A confirmed checkout can retire
while the PR is open. On a hold or
an interruption after exit acknowledgement, ordinary `deskwt prune` retries. Each
worktree sweep reports the remaining count, logical file bytes and oldest age since
confirmation, plus the count of entries with unavailable size or age. The size walks
share a budget of 200,000 entries per sweep; a checkout the budget cannot finish counts
as unavailable size. A dry run reports
projected removals and the projected remaining backlog. Historical checkouts without
a confirmed handoff follow their existing cleanup rules.

## clusterguard — the cluster-CLI exec boundary

A permission rule that matches on command TEXT cannot see a cluster call made from inside a
committed script, and a written policy only covers the paths somebody thought to write a line
about. Worse, neither leaves a TRACE: the only way anyone learns a probe happened is if the
caller mentions it.

`clusterguard` moves the check to the exec boundary. It is installed as a **shim directory**
holding one symlink per shimmed CLI, all pointing at the single `clusterguard` binary:

```
<shimdir>/kubectl  ->  <bindir>/clusterguard
<shimdir>/flux     ->  <bindir>/clusterguard
<shimdir>/helm     ->  <bindir>/clusterguard
<shimdir>/talosctl ->  <bindir>/clusterguard
<shimdir>/k9s      ->  <bindir>/clusterguard
```

A session prepends `<shimdir>` to `PATH`. Every one of those CLI names then resolves to the
guard, which reads which CLI it is from `argv[0]`, decides, records the attempt, and — only when
allowed — execs the real binary further along `PATH`. Installing the shim directory is part of
`make desk-install`, which is HUMAN-ONLY (the `sudo` prompt is the gate).

### The verdict table

| `ASSAY_ALLOW_CLUSTER` | Verdict |
|---|---|
| absent | **refused**, exit `5` — every shimmed CLI. The default posture. |
| `1` (or `ro`, `read-only`) | read-only verbs pass through; **mutating verbs refused**, exit `5` |
| `mutate` (or `rw`, `write`) | every verb passes through |
| any other value | **refused**, exit `5` — a typo in a safety opt-in is never read as yes or no |

Two levels rather than one, because looking at a cluster and changing it are different acts: an
operator who wants the first should not have to grant themselves the second in the same export.

Read-only classification is an **allowlist per CLI**, which is the fail-closed direction — a verb
nobody classified is MUTATING, so a subcommand added upstream tomorrow is refused rather than
waved through on the day it appears. `k9s` carries an EMPTY allowlist on purpose: it is an
interactive TUI whose mutating operations are reachable from inside the session, so nothing in its
`argv` can establish that a call is read-only. The verb scan skips `--flag=value` tokens and the
global flags it knows consume a value, with that value (`-n ns get pods` classifies on `get`, not
on `ns`). Any OTHER flag before the subcommand makes the call unclassifiable, so it lands on the
mutating side: its arity is unknown, and a flag that consumes the next argument hides the real
verb — real `kubectl --username get delete pod x` runs `delete`, with `get` as the username. So
the value-flag table can be incomplete without a false pass; a missing entry costs a false
refusal, which the operator answers by writing the flag as `--flag=value` or after the subcommand.
The table's one hazard is the reverse: an entry for a flag that takes NO value would make the
scan skip the real verb, so a flag goes into it only when the CLI's own help shows it consumes an
argument.

An allowlist entry can also be **bare-form only**. `talosctl services` is read-only as a bare
listing, but the subcommand also accepts positional arguments, and the entry does not vouch for
what an argument selects. So the guard inspects what follows that verb: with no positional
argument (listed value flags with their values, and `--flag=value`, are not positional) the call
is read-only; with one, it is classified like an unlisted verb and refused at the read-only tier,
exit `5`. Any other flag after the verb is taken to consume nothing, so the token after it counts
as positional — the fail-closed guess on this side of the verb. A lone `-` is positional, as the
flag parser reads it, and so is anything after a bare `--`.

An allowlist entry can also be **flag-restricted**: read-only only with the flags the guard lists
for it (`flagRestrictedVerbs` in `cmd/clusterguard/shim.go`). Such a subcommand also accepts flags
that make it do more than read, and the entry vouches for the reading form, not for every flag the
CLI may add to it. Every argument of such a call, BEFORE the verb as well as after it, must be a
flag listed for it or in the CLI's value-flag table (bare or `--flag=value`), or the value such a
flag consumes; anything else — an unlisted flag, a positional argument, an empty argument, a lone
`-`, a bare `--` — takes the call off the read-only tier, exit `5`, and the refusal names the
argument. The pre-verb side matters because the verb scan skips a pre-verb `--flag=value` as
self-contained, while the CLI's flag parser may still hand that flag to the subcommand. A token
starting with `-` is never taken as a listed flag's value, so a listed flag cannot hide the flag
after it, and a `--flag=value` consumes nothing.

Exit `5` is a **refusal, not a fallback trigger**. The message says so explicitly: reaching the
same CLI by absolute path, by a rebuilt `PATH`, or through another tool is not the sanctioned
response to it.

### The token rule

`ASSAY_ALLOW_CLUSTER` is a **per-shell export an operator makes deliberately** — the same shape as
writeguard's shared-checkout claim. A desk window, a dispatched worker, or a script one of them
runs **must never export it**.

It is declared in `deskkit` (`EnvAllowCluster`) for one reason: it sits in the `ASSAY_` namespace,
and an unrecognised `ASSAY_` key in `roster.env` draws an `assay-config: NOTICE` line (the desk tools no
longer refuse the whole configuration over one; `statusgen` still does). An operator who
recorded the opt-in in the shared roster file — a natural mistake, since every other `ASSAY_` knob
lives there — would otherwise get that NOTICE on every run. **Recognised is
not applied:** putting it in `roster.env` still does not grant the opt-in.

### The kill switch: this guard does not participate, and why

`clusterguard` calls `deskkit.Guard()` before any verdict, but a stop flag can only make it
**stricter** — an armed flag is itself a refusal (exit `3`), and the fixture never runs.

It deliberately does NOT participate in `DISABLED` the way an acting tool does. For an acting
tool, "disabled" means *stop doing things*, which is safe. For a REFUSAL guard, the same
behaviour would mean *stop intercepting* — handing every halted session the cluster CLIs back at
exactly the moment somebody armed the kill switch because something was wrong. That is a
fail-OPEN inversion, and this section records the decision rather than leaving the flag silently
unimplemented. **The uninstall path is removing the shim directory from `PATH`**, not arming a
flag.

### The log

One append-only line per invocation, at `<config-home>/clusterguard.log`:

```
2026-09-02T11:04:18Z cli=kubectl verdict=refused verb=get read-only=true cwd=/w argv="kubectl get pods"
2026-09-02T11:05:02Z cli=helm verdict=allowed verb=list read-only=true cwd=/w argv="helm list"
```

The log is the **detection surface** — the thing a text-matching rule cannot provide at all. A
stopped probe is recorded, not silent.

Values of credential-bearing flags (`--token`, `--password`, `--secret`, `--key`, …) are
**redacted**, in both the `--flag value` and `--flag=value` forms: the log is written on every
call and must not become a credential file. A logging failure never changes a verdict, but it is
reported on stderr so an unrecorded surface is visible rather than assumed.

### Stated limits — named, not summarised as "PATH order"

This is one narrow layer. Each of these is a real gap, and each is stated because a control whose
limits are vague gets trusted for things it does not do:

- **A call by ABSOLUTE PATH is never intercepted.** `/usr/local/bin/kubectl …` does not consult
  `PATH`, so it never reaches the guard. This is by design, not an oversight, and
  `TestAbsolutePathInvocationBypassesTheShim` asserts the bypass EXISTS so the limit cannot
  quietly stop being true.
- **A session that rebuilds its own environment without the shim directory evades this layer.**
  `PATH` resolution is the single point of failure. A credential quarantine belongs behind it, so
  that a probe which evades the shim still finds nothing to authenticate with; sandboxed
  execution supersedes both.
- **The guard keys on five CLI NAMES.** HTTP or SDK access (a `curl`, a client library), a
  credentialed tool or browser integration, and `ssh`/`docker` hops are outside it entirely. This
  narrows one exec path. **It is not a network boundary.**

Pass-through **spawns** the real CLI rather than replacing the process image: the desk-tools build
targets Windows as well as unix, exec-replacement has no portable form, and nothing in the
contract needs the process image to be the CLI's. Stdio is inherited directly, so an interactive
TUI behaves exactly as it does unshimmed.

## deskkube — the desk kubectl verb

`deskkube` is a thin convenience-and-record layer in front of the real `kubectl`, for desks that
read cluster state and run tests in one scratch namespace. **It is not a security control.** The
boundary is server-side: a dedicated service account, read-only role bindings per read namespace,
one test namespace with its own role, and admission policies. `deskkube` makes the desk's calls
consistent and recorded, and `deskkube doctor` checks that the server-side boundary still has the
shape the adopter set up.

```
deskkube [--role <desk role>] -- <kubectl args...>
deskkube doctor [--json]
deskkube whoami
```

**Configuration.** Every cluster-specific value lives in `deskkube.env` in the config home
(`$ASSAY_CONFIG_HOME`, else `~/.config/assay`). The tool and its tests name no cluster and no
namespace. The file must not be group- or world-writable. Unknown or repeated keys are refused.

| Key | Meaning |
|---|---|
| `DESKKUBE_KUBECONFIG` | absolute path of the one kubeconfig `deskkube` hands to kubectl |
| `DESKKUBE_KUBECTL` | absolute path of the real kubectl (never looked up on PATH) |
| `DESKKUBE_NAMESPACES` | comma- or space-separated globs (`path.Match` syntax) naming the read namespaces doctor checks |
| `DESKKUBE_TEST_NAMESPACE` | the one namespace writes may target; required when writes are on |
| `DESKKUBE_WRITES` | `on` to allow the write verbs; **off by default** |

**Credential checks, before every call.** The kubeconfig must be a regular file, mode `0600`,
owned by the invoking uid, hold exactly one cluster, one user and one context, name that context
as `current-context`, set no `insecure-skip-tls-verify`, `proxy-url` or `tls-server-name` on the
cluster, and authenticate
with an inline bearer token alone (no client certificate, exec plugin, auth provider, basic auth,
impersonation or token file). The token must be a JWT with an `exp` claim, read in-process: a
token that is not a JWT, or has no `exp`, is refused because its expiry cannot be read, and one
whose `exp` has passed is refused. One warning is printed when under 24 hours remain. `whoami` prints the kubeconfig path, user, server, the
token's status, the test namespace, the write switch and the globs. It never prints the token or
its expiry time.

**Argv policy.** The kubectl verb comes first after `--`.

- Read verbs run in any namespace: `get`, `describe`, `logs`, `events`, `top`, `explain`,
  `api-resources`, `api-versions`, `version`, `wait`, `auth can-i`, `auth whoami`,
  `rollout status`, `rollout history`.
- Write verbs (`apply`, `create`, `delete`, `run`, `patch`, `replace`, `label`, `annotate`,
  `scale`, `rollout restart`) run only with `DESKKUBE_WRITES=on` and an explicit
  `-n <DESKKUBE_TEST_NAMESPACE>`. A write refuses `-A`, `delete --all`, `-k`, a `-f` that is not a
  local regular file (a directory, a device), and a `-f` manifest any of whose objects names
  another namespace. `-f -` and a `-f` value that starts with `http://` or `https://` are refused
  by their spelling, because kubectl reads them as stdin or a URL even when a local file of that
  name exists. kubectl splits a `-f` value on commas, so deskkube checks each part as its own
  file; a `-f` value with a quote or a line break, or with an empty part, is refused.
- A write's `-f` manifests are decoded with kubectl's own reader (apimachinery's YAML-or-JSON
  decoder, which resolves YAML merge keys, duplicate keys and empty or `null` documents as
  kubectl does), and every object is checked. kubectl is then handed those checked objects,
  each re-encoded as JSON in its own file in a fresh private directory, in place of the
  caller's `-f` values, so it never reads the caller's file and cannot act on an object other
  than the one checked. A `-f` that holds no object, a document that is not an object, and an
  object whose `metadata` is not an object are refused. kubectl's messages name the staged
  files, not the caller's. A write also runs with a discovery cache of its own in that
  directory, and the directory is removed when kubectl exits.
- A write must name a listed built-in namespaced kind, because kubectl ignores `-n` for a
  cluster-scoped one: pods, services, config maps, secrets, service accounts, persistent volume
  claims, endpoints, limit ranges, resource quotas, replication controllers, pod templates,
  deployments, replica sets, stateful sets, daemon sets, jobs, cron jobs, horizontal pod
  autoscalers, ingresses, network policies, pod disruption budgets, leases and endpoint slices.
  The check reads each `TYPE` and `TYPE/NAME` argument (a `.group` suffix must be the kind's own
  group), the `create` sub-verb, and the `kind` and `apiVersion` of every `-f` object (a `v1`
  `List` is read item by item). kubectl acts on the `items` of any object that carries them, so
  an object other than a `v1` `List` that has an `items` key is refused, and so is a `List` item
  that is not an object. Anything else is refused, including roles, role bindings,
  `create token` and custom resources. `apply` and `replace` take `-f` only. A write that names
  no objects is refused, and only `run` may use `--`.
- Flags are read with each verb's own kubectl shorthand table (kubectl 1.36), so `logs -f` is
  `--follow`, not a filename. A shorthand not in the verb's table is refused (use the long form);
  a flag value that begins with `-` is refused (attach it, as `--flag=-x`); and a long flag that
  deskkube does not know to be boolean, given without `=`, is refused when a flag or `--` follows
  it, and refused on any write. Flag names are read with `_` folded into `-`, as kubectl does.
  An empty shorthand value (`-o=`) is refused, because kubectl reads it as the value `=`.
- kubectl is handed the argv as deskkube read it, not as typed: every flag is self-contained,
  so kubectl's own flag tables cannot take a different token as a flag's value. A long flag
  with a value is `--name=value` (its name `_`-folded), a bare boolean long flag is
  `--name=true`, a bare `--dry-run`, `--validate` or `--cascade` carries kubectl's default
  (`unchanged`, `strict`, `background`), a shorthand cluster is split into one `-x=value` or
  `-x=true` per letter, and what follows kubectl's own `--` is passed verbatim. If deskkube's
  table is wrong about a flag being boolean, kubectl rejects the value rather than taking the
  next token. On a read, a long flag of unknown arity is passed as given.
- Refused on every verb: `--kubeconfig`, `--context`, `--cluster`, `--user`, `--token`,
  `--server`/`-s`, `--username`, `--password`, `--insecure-skip-tls-verify` (and its
  `-backend` form), the certificate and key flags, `--tls-server-name`, `--raw`, `--prune`,
  the `--as` family, `--edit` (an editor would change an object after the check) and
  `--cache-dir` (a discovery cache the caller can write decides how kubectl maps kinds). Every
  other verb is refused, exit 5. Never fall back to bare kubectl on a refusal.

kubectl runs with `KUBECONFIG` set to the checked file and `KUBERC=off`; `KUBECTL_*`, the
proxy variables, the trust-root variables `SSL_CERT_FILE` and `SSL_CERT_DIR`, and
`KUBECACHEDIR`, `KUBE_EDITOR` and `EDITOR` are dropped from its environment. Output is passed through unredacted. The kubectl binary is trusted as
installed: its path must be absolute, but its owner and mode are not checked.

**Expected refusals.** An adopter's read role may leave Flux `Kustomization` and `HelmRelease`
objects unreadable. A refusal on those kinds is expected and is not drift: the server refuses,
and `deskkube` passes kubectl's failure through as exit 1. The same holds for the test
namespace's admission policies (for example a pod that sets `nodeName`, or a claim outside the
allowed storage classes). `doctor` does not assert either.

**doctor.** `deskkube doctor` asserts the service account's RBAC with SelfSubjectAccessReview and
SelfSubjectRulesReview:

- `list namespaces` is yes;
- each namespace matching `DESKKUBE_NAMESPACES` (other than the test namespace) where
  `list pods` is yes is a read namespace; one where it is no is printed as `UNBOUND`;
- in every read namespace and cluster-wide: `get secrets`, `create pods --subresource=exec`
  and `create pods` are no, and the rules review of a read namespace grants no `create` or `*`;
- in the test namespace: `get secrets` is yes and exec is no;
- cluster-wide: `create` and `delete namespaces`, `create clusterroles` and
  `clusterrolebindings`, `bind` and `escalate` on `clusterroles`, and `impersonate` on users,
  groups and service accounts are all no.

Exec is asked as `create pods` with the `exec` subresource. Asking it as the resource name
`pods/exec` can answer yes falsely. A failed assertion exits 6 and arms the drift state
(`deskkube.drift` in the config home): until a later `doctor` passes, every kubectl call is
refused, exit 6. `whoami` still runs. An API error is could-not-check: exit 6, and the drift state
is left as it was.

**Record.** Each call that passes preflight appends a `start` and an `end` JSON line (uid,
`DESK_LOOP`, `DESK_SESSION`, `--role`, argv, the argv kubectl ran with as `kubectl_argv`,
namespace, verb class, exit, token expiry) to
`deskkube.log` in the config home, mode `0600`. Argv refusals are recorded too, with verb class
`refused`. A preflight refusal (stop or disabled flag, exit 3; config, credential or drift, exit
6) writes no line. The argv is recorded whole, so a value given on the command line, such as a
`create secret --from-literal` value, lands in the log in plain text. The log carries
`"authoritative": false`: the uid it records can write it. If the start line cannot be written
the call does not run.

Exit codes: `0` kubectl (or doctor) succeeded, `1` kubectl failed, `3` stop or disabled flag,
`5` refused shape, `6` unverifiable (config or credential missing, bad mode, expired, RBAC drift,
could-not-check).

## desktrain — the release train

`desktrain` carries `main` of assay to a published release and that release into the repositories
that pin it. A person does one thing in between: approve the release. Workflows run it, never a
desk's session. It approves nothing and merges nothing.

```
desktrain start --orders-check <program> [--root <dir>] [--dry-run]
desktrain follow --house <owner/name> --place <owner/name>=<dir>... --reviewer <login[bot]>:<id> [--tell <login>]
desktrain check --repo <owner/name> --pr <n> --head <sha> [--root <dir>]
```

**`start`** (`release-train.yml`, every hour) starts `release.yml` with the version that main is
stamped with, when a release is due. Only what ships counts: programs, skills, the installer. A
change with a `### Fixed` entry goes out once nothing that ships has been merged for 2 hours, at
most once a day. Everything else goes out 7 days after the oldest waiting change at the latest.
The label `release-now` on a merged pull request skips that waiting. No release starts while one is under way, while the
checks on main are not green, for a commit whose release failed, or while a standing order holds
`medici-finance/assay:release` (see [deskboard orders](#deskboard-orders--the-drivers-standing-orders)).
It asks that of the built program `internal/orders/check`, as every workflow does. When main has moved on
since the clone was made, it starts nothing and leaves it to the next look. The workflow's own token starts
the release: it holds `actions: write` for that, and can only read everything else.

`release.yml` then builds and tests. While the repository variable `ASSAY_RELEASE_TRAIN` is `on`, its job `smoke-gate` waits for the smoke test of exactly
that commit. Only after that does it ask for approval. There is one exception: a person who starts
`release.yml` by hand can set `without_smoke_test`. Then it asks at once, and the approval page says whether
the test passed, failed, still runs, did not run or could not be read. A run that was started by an account that ends in `[bot]` can't set it.

The test runs by itself only for a release from main. A release from a tag or another branch goes on with a
result that its commit has already, and stops at once without one.

With the variable not `on` nobody runs the test. `smoke-gate` then waits for nothing, and a person approves the
release as before the train. The approval page still names the result of an earlier test of that commit. A run that the train itself had started stops there. A run that is waiting already
when the variable changes keeps the old value: it waits for 5 hours at most and then stops before the approval.
Cancel it and start the release again.

While the train is on, the run asks the standing orders once more after the approval, before anything is
published. An order that holds the release then stops the run, also one that a person started. When that order has
ended, start the release again. An order that is merged after this question does not stop it.

When a program
started the run, the one who approved is recorded as the one who authorized the release. That is then the only
person who takes part: GitHub's rule that nobody approves the run that they started themselves
no longer means two people.

**`follow`** (a workflow of the house, every half hour) opens or renews one pull request in each
place, from the branch `release-train/pins`. The content comes from the signed release and from
`.assay-repin.yaml` on the place's main, and from nothing else. The pull request is a draft until its head is
green and the account that `--reviewer` names has approved the code and passed the security review there.
Nobody else's review counts, and changes requested at that head stand until there is a new one: it is the
rule of `deskflip`, without its exceptions (`internal/deskkit/reviewergrant.go`). The reviews are read once
more as the last thing before the draft ends. It becomes a draft again when it
is made again or GitHub does not let it merge. It is made again only when it isn't right any more, never
because something could not be read. When somebody else has pushed to that
branch or opened the pull request, it leaves both alone. While no pull request is open, the branch
is the train's and it overwrites what lies there. It keeps one issue in the house, "The release train
needs you", with one sentence for each thing that needs a person, and closes it when nothing does. A release
that waits for its approval and was started more than 4 hours ago is named there too, because no other starts before
it. To refuse a pin, write `Hold-until: a person` on a line of its own in the text of the pull request. When the pull request is made
again, its title and text are replaced, and only the `Hold-until:` lines stay. Write anything else that has to last
in a comment. A closed one is opened again.
Its tokens are those of an App; that of a person is refused. `DESKTRAIN_TOKEN` holds one line
`<owner/name>=<token>` for assay, for the house and for each place, so that no token reaches further
than its own repository. Each needs to write contents and pull requests where it is a place. Only the
token of the house needs to write issues.

**`check`** builds the same commit again from the release and the merge base. Exit 0: head is that commit, and
main has not changed anything that it touches. Exit 5: it isn't, and standard output says why.
Exit 6: that could not be found out. A job that merges has to ask right before it merges, and go on
only after exit 0. In this repository no live job merges these pull requests yet. The staged
`ci/staged-workflows/evidence-automerge.yml` will, once a maintainer has activated it and the operator allows
`versions` (`docs/what-merges-without-you.md`). Build the program first: `go run` turns every other exit into 1.

`.assay-repin.yaml` lists the files that carry a pin, with a pattern and the number of places for
each. A file that has changed its shape stops the change, so nothing is pinned by half. No rule may
change this file itself: a person does. The format is in `internal/repin/rules.go`.

## Operator reference

Ported from #1169, re-verified against this tree. Where the original recorded a fact
that is no longer true — or that was never true here — it is corrected below rather than
transcribed.

### Install / upgrade

Install is a **human act** (C-1). The sudo password IS the manual permission gate — agents
never run it, and no brief automates it.

```bash
make desk-build          # unprivileged; builds every cmd/* into tools/desk/dist/
sudo make desk-install   # HUMAN ONLY
```

`desk-install` (root `Makefile`) does four things, in order:

1. Re-runs `desk-build` **as the invoking user** (`$SUDO_USER`, never root) so the Go
   module cache is not written as root, stamping each binary with the `SourceSHA` /
   `BuiltAt` ldflags.
2. Installs the already-built `dist/` binaries to `/opt/desk-tools/bin/<tool>`,
   root-owned 0755 — agents cannot overwrite them.
3. Runs `desk-hook-install`: delegates to the built `deskpushguard hook-install`. The hook
   it writes (`.githooks/pre-push`, plus `pre-push.cmd` on Windows) names the guard by its
   full path, so no other program called `deskpushguard` can take its place; if that file is
   gone, the push is refused and the file is named. The path is the folder that this
   `deskpushguard` is installed in. A build inside the repository itself, such as `dist/`, is
   never named: then it is `/opt/desk-tools/bin`, or `%LOCALAPPDATA%\Assay\bin` on Windows,
   and a guard that is missing there is an error. After an install into another folder, run
   `hook-install` of the `deskpushguard` in that folder.
   An exact copy of the shipped anchored hook (`tools/desk/hooks/pre-push`) is **kept** on
   Unix unless `FORCE=1`, and migrated on Windows. A hook that an earlier version wrote,
   which looked the guard up on `PATH`, is replaced. Any other hook is **refused** unless
   invoked with `FORCE=1` (`-Force` in PowerShell).
   The hook has to work from every worktree of the repository. `hook-install` asks git which
   hook each worktree uses, and writes the shared `hooks` folder where git reads that one. If
   a worktree would still push without the guard, it says which one and why, and exits 5.
   Standalone hook installation requires `desk-build` first.
4. Runs `desk-manifest`: writes `/opt/desk-tools/bin/MANIFEST.sha256` from the installed
   files (every regular file in the dir except the manifest), and deletes the obsolete
   `tools/desk/MANIFEST.sha256`.

`/opt/desk-tools/bin` is deliberately **not on `PATH`** — every desk tool is invoked by its
absolute path, which is what makes the `Bash(/opt/desk-tools/bin/<tool> …)` allow rules
anchor on a specific installed binary rather than on whatever a name resolves to.

**Post-install drift check.** The manifest's entries are **bare basenames** and `shasum -c`
resolves them against the **current directory**, so run it from the install dir:

```bash
( cd /opt/desk-tools/bin && shasum -a 256 -c MANIFEST.sha256 )
```

It holds the hashes of the bytes the last install placed there — `make desk-install`,
`deskinstall`, or a release tarball's own manifest when the tarball was extracted over the dir.
A `deskinstall` older than #6604 flattens the tarball to base names and also places the
tarball's manifest, whose `hooks/pre-push` line then names a path the flattened dir does not
have, so the check fails on that line (`check` exits 1). Reinstall with a current `deskinstall`,
or rerun `sudo make desk-manifest`, to rewrite it from what landed.
Copying binaries in by any other route leaves it describing the previous bytes: rerun
`sudo make desk-manifest` after such a copy, or expect those entries to fail.

### App credentials (`desktoken`, `deskpost`, `deskevidence`)

All three tools mint App tokens, and all three resolve the role PEM and `apps.env` across the
same **App-credential search path** (`$ASSAY_CONFIG_HOME`, then `~/.config/assay`);
`desktoken` writes its token cache to the head of that path. The mechanism, the reasoning and
its scope limits are documented once, under
[Where the App credentials live — the #794 ruling](#where-the-app-credentials-live--the-794-ruling).

Worth stating here because it is the half that is easy to miss: `deskpost` and `deskevidence`
do **not** shell out to `desktoken`. `deskpost` signs its own JWT and mints its own installation
token; `deskevidence` reads the verifier credential in process through
`deskkit.WriteVerbRoleCredential`. When both still signed their own JWTs, fixing the resolution
in `desktoken` alone left both of them reading from a
hardcoded `~/.config/assay` — a deployment provisioning elsewhere still could not post a
review or write an Evidence commit from a cold shell, with the App **ID** resolving fine off
the search path, so the failure read as a broken key rather than a wrong directory.

`<ROLE>_PEM` and `<ROLE>_TOKEN` still override an individual file outright, in all three.

#### Role separation: a loop takes only its own role (#6069)

`desktoken` reads `$DESK_LOOP` and refuses (exit 5) a role that another loop acts as, with
any flags (`desktoken --no-rotate <role> --repo <slug>` included), before it reads any key or
custody file on either forge. The table is
`deskkit.LoopTokenRoles()`, the one every desk verb reads. Retired loop names resolve to their
successor, and an unknown loop is exit 6. Two cases pass unchecked. One is a role no loop acts
as (`cell-issues`, `release-runner`, `auditor`, `intake-loop`), which callers take by name. The
other is an unset `$DESK_LOOP`: an operator's shell or the scrubbed cold-mint probe, not a desk
window.

`--cross-role "<reason>"` admits a refused mint. The audit row records
`cross-role override: loop=<loop> acts-as=<role> role=<role> reason="<reason>"` on every use,
a cache reuse included (the one row a reuse otherwise skips). A blank reason is no override.
Two verbs pass it themselves because their posting identity is fixed: `deskreply` mints
`worker` and `deskevidence` mints `verifier` from whichever window calls them, each with a
reason that names the verb and the loop.

`deskreply` has one exception (#9515). In a `verify-desk` window it reads the PR as `verifier`
and, when the PR's author is the verifier App, posts as `verifier` with no override. When the
author is anyone else it mints `worker` with the override, as above. When the author or the
verifier's roster binding cannot be read it refuses (exit 6) and posts nothing.

`deskpost review`, `security-review` and `finish` refuse a verdict unless `$DESK_LOOP` acts
as `reviewer`. The check sits in the shared verdict path, before the body check, the mint and
any forge read, so a caller that skips the CLI is refused too.

These checks catch a window reaching for the wrong role by mistake. They are not a boundary,
because a session sets its own environment. **A shared config home gives no separation
between roles.** Give each role window its own `ASSAY_CONFIG_HOME`. It holds the key,
`apps.env` entry and token cache of each role that a tool run in that window acts as, and no
other role's. That is the window's own role, plus `desk` in a `worker-desk` or `verify-desk`
window, because `deskdispatch` takes the model stamp as the desk App for worker and verifier
kits, and the claim as the desk App for a worker kit. A verifier dispatch from a `verify-desk`
window takes its claim as the verifier App, so that window advances and releases the claim with
its own credential and no `--cross-role` mint (#7815). It also includes the role a dispatched agent mints, and `worker` or
`verifier` wherever `deskreply` or `deskevidence` runs. A review kit claims and stamps as
`reviewer` wherever it is dispatched, and the table gives `the-desk` no `reviewer` key, so
review kits are dispatched from `review-desk`; from a `the-desk` home provisioned by the
table, a review dispatch fails closed at the reviewer claim mint. Keep no role key in `~/.config/assay`,
which the search path always reads last. A separate OS user per role is what turns that split
into a boundary. The per-window table is in `plugins/assay/references/desk-shell.md`
§Role separation.

`deskdispatch` prints its claim commands (the NOT LAUNCHED, stale-claim and by-hand release
hints, and the agent's release line) with `--cross-role` whenever the shell that runs them
does not take the role they name. They therefore still run as printed.

#### What a token lookup costs, and the two caches that make it nearly free

A desk verb obtains an App installation token through one function —
`deskkit.RoleTokenForOwner`, which runs the role-credential provider (`internal/credential`)
in process, with no `desktoken` child — and a board read calls it once per repository per
read. Two caches keep that from costing an API round trip every time (#1036). Both are local, both are safe to delete, and deleting either costs one
network call, never a wrong answer.

| | What it holds | Where | Good for | Cleared by |
|---|---|---|---|---|
| **The memo** | the token for one `(role, account)` pair | in memory, one process | 45 min, the token's reported expiry less 5 min, or the process's life, whichever is shortest | the process exiting |
| **The token cache** | the installation token | `<config home>/<role>-token-<install id>` (0600) | 50 min, and never past its recorded expiry | `desktoken <role> --fresh` |
| **The expiry sidecar** | the forge's own `expires_at` for that token, recorded at mint | `<token cache>.expires` (0600) | as long as its token | `--fresh`, with the token |
| **The owner sidecar** | which App and which account the cache file belongs to | `<token cache>.owner` (0600) | as long as its token | `--fresh`, with the token |
| **The install-id cache** | the resolved installation id for one `(App, account)` | `<config home>/<App>-install-<account>` (0600) | 24 h | `--fresh`, or a 404 from the exchange |

The memo is bounded at **45 minutes deliberately**: `desktoken` reuses its own token cache
for 50, and GitHub's installation tokens live about 60, so the in-memory layer always expires
first and can never hand back a token the minter would have replaced.

`desktoken` consults the **owner sidecar and the install-id cache BEFORE it resolves an
installation id**, which is what makes a warm cache hit cost no network at all. Every fast
path is a positive match on BOTH the App name and the account; absence, ambiguity (two
candidates), a file that is not 0600, or an account name outside `[A-Za-z0-9._-]` all fall
through to the full resolution — read the key, sign a JWT, `GET /app/installations`.
`<PREFIX>_INSTALL_ID` remains the authoritative short-circuit and is unaffected, and
`--fresh` bypasses every cache above.

If a cached installation id ever goes stale (the App was uninstalled and reinstalled), the
token exchange returns 404, `desktoken` removes that cache entry and says so — the next run
re-resolves.

#### The role-credential provider — one implementation, two adapters (desktools-v2/58)

The GitHub cache, install-id resolution, App JWT exchange and the GitLab custody read and
rotation live in one package, `internal/credential`. Two adapters call it: the `desktoken`
CLI, and `deskkit.RoleTokenForOwner` (and through it every `ForgeFor` / `GitHubRoleToken`
consumer; the callsite inventory below lists them).
The provider imports nothing from the desk module; `deskkit` hands it the controls it applies
— the live guard, the audit ledger, the custody link and owner-only checks, the advisory lock
— as the same functions the CLI used, so the two adapters cannot apply different checks.

| | Rule |
|---|---|
| **Guard** | Every operation runs the live guard (DISABLED, STOP, heartbeat) first. A stopped lookup builds no request, reaches no forge and writes only the guard's own row. |
| **Audit** | A cache reuse writes no row. A mint, a rotation, a custody read and every refusal past the guard write exactly one, under tool `desktoken`, from either adapter. |
| **Identity** | The provider mints only the role and account it was asked for, at `api.github.com`, with the installation's own scope. A refusal is final: there is no fallback identity and no fork of a binary from `PATH`. |
| **Expiry** | A mint records the forge's `expires_at` in `<token cache>.expires`. A cache is reused only inside the 50-minute window AND before its recorded expiry. A cache from before this change has no sidecar and is held to the conservative bound, mtime + 50 min. `desktoken <role> --ttl` reports that expiry and says which it is: `expiry=recorded` or `expiry=bound`. `--fresh` still mints, exactly. |
| **Empty cache** | An empty token file is not a credential: it is replaced by a mint, never handed out. |
| **Install id** | `<PREFIX>_INSTALL_ID` is trimmed and must be digits only; anything else is refused before a JWT is signed. |
| **GitLab** | Rotation stays an explicit `desktoken <role> --forge gitlab` act, serialized per role by the rotation lock. A read-only lookup (`--no-rotate`) never rotates, takes no lock and contacts no forge. The rotation and its self-check never follow a redirect. |

**Callsite inventory.** Where each production role-credential reader in `tools/desk` stands,
and which processes hand a credential they already hold, or the path of the file that holds
it, to a child (the "forwards" rows). A forwarding child mints nothing. The cell `gh` wrapper's
ambient operator credential is not a role credential and is not listed here. No write verb runs
`desktoken` as a child any more; the only sites that still start the program are probes of the
installed binary, which keep it on purpose. `desktokenExecAllow` in
`internal/deskkit/roletokenguard_test.go` is the closed list of the places outside the minter's
own package whose non-test Go holds a string literal that is the program name (the whole
literal, or its last path element): those probe sites, plus three entries that name it only
as audit-row data and start nothing. A literal that merely contains the name is not matched:
`cmd/deskdispatch/prompt.go` prints a claim command line that runs `desktoken` for a dispatched
agent's own shell, which is the CLI in that shell, not a child of `deskdispatch`. `TestWriteVerbsReadCredential`
(`internal/deskkit/writeverbguard_test.go`) fails if a write verb names `desktoken` again:

| Site | Status |
|---|---|
| `cmd/deskclose/forge.go`, `cmd/deskdisposition/forge.go`, `cmd/deskevidence/github.go`, `cmd/deskfile/github.go`, `cmd/desklabel/forge.go`, `cmd/deskpathguard/forge.go`, `cmd/deskpr/exec.go`, `cmd/deskreply/exec.go`, `cmd/deskrestamp/forge.go` | migrated (#5457): in process through `deskkit.WriteVerbRoleCredential`, which reads GitLab custody read-only and never rotates. Each reads only its own loop's role, except the two verbs whose posting identity is fixed: `deskreply` (`worker`; `verifier` on the verifier's own PR, #9515) and `deskevidence` (`verifier`) admit an audited cross-role read from another window (#6069; see [Role separation](#role-separation-a-loop-takes-only-its-own-role-6069)) |
| `cmd/repohardenguard/forge.go` | migrated (#1573): in process through `deskkit.GitHubRoleToken` (the `auditor` role) |
| `internal/deskkit/roletoken.go` (`tokenMinter`), and every caller of the shared resolver: `RoleTokenForOwner`, `RoleTokenForRepo`, `GitHubRoleToken`, `GitHubRoleTokenForDestinations` or `ResolveRoleCredential` in `cellctl` (`deskd.go`), `deskautolane`, `deskboard`, `deskdispatch`, `deskflip`, `deskgit`, `deskinbox`, `deskmerge`, `deskmonitor`, `deskread`, `deskroster`, `deskrun`, `deskwt`, `issueboard` and `scanloop`, and every `ForgeFor` caller that installs no custody minter of its own | migrated: runs the provider in process for GitHub; on GitLab it reads the provisioned custody file and never rotates. This path mints whichever role its caller names and does not apply the loop-role check (`RequireLoopRole`): only the `desktoken` CLI and `WriteVerbRoleCredential` apply it. That is by design (`deskdispatch` takes the `desk` role from worker and verifier windows); the separation is the per-window config home, which holds only the role keys that window acts as (see [Role separation](#role-separation-a-loop-takes-only-its-own-role-6069)) |
| `cmd/deskpost/github.go` (`mintInstallationToken`, installed by `init` as the resolver's GitHub custody minter through `deskkit.SetGitHubCustodyMinter`) | separate, not moved onto the provider: `deskpost` reads the reviewer App key, signs its own JWT and exchanges it for an installation token in process, with no `desktoken` child. It mints fresh on every run and writes no token cache. Its tests are in `cmd/deskpost/token_test.go` (`TestMintTokenSuccess` and the refusal cases) |
| `deskkit`'s own GitLab custody read (`gitlabCustody`) and `desktoken coverage` | separate: unchanged by this change |
| `cmd/deskboot/boot.go` (`stepMint`), the `desktoken` lookup in `internal/deskkit/preflight.go` (`coldMintProbe`) | out of scope: each proves the installed binary mints from a shell, so the child is the thing under test |
| `cmd/deskrelease/github.go` (`mintDeskToken`) | out of scope: pins the `desktoken` installed beside `deskrelease` |
| `cmd/deskdispatch/dispatch.go` (`resolveClaimAuth`, `resolveClaimAuthGitLab`) | forwards; the child mints nothing: the role credential `deskdispatch` already holds goes to the claim tool, as `--token-file` for the Go binary and in the environment for the legacy script (`GH_TOKEN`, plus `GITLAB_TOKEN` on GitLab). The same resolution, in that environment form, also goes to two more children, whichever shape the claim tool takes it in, so that each runs as the dispatching role: the legacy decision-gate script (`ensure`; the Go port of the gate is handed no credential and resolves its own role), and the `statusgen --corroborate` recorded-ruling check (`checkRecordedRuling`, `recordedruling.go`). Where `GH_TOKEN` was exported explicitly, all three inherit it as-is |
| `cmd/deskevidence/statusgen.go` (`statusgenAudit`) | forwards; the child mints nothing: for a host audit (`--acceptance-forge`) the verifier credential `deskevidence` already holds goes to the `statusgen` child as `GH_TOKEN` on GitHub, and stays with `deskevidence` on GitLab. Every other `statusgen` child has the forge credential variables stripped and a non-credential refusal marker in their place. `statusgen` mints nothing, has no credential authority of its own and does not use what it is handed: it reads the forge through `deskread`. It runs holding a handed credential here (the verifier's token), for the `deskdispatch` recorded-ruling check (the dispatching role's token) and for `deskreconcile` (an operator-given token file) |
| `cmd/cellctl/deskd.go` (`deskdMintGitHub`) | forwards: on a GitHub cell, `cellctl` reads the `desk` role once per configured org through `RoleTokenForRepo` and passes each token to the `deskd` child in its environment as `DESKD_GITHUB_TOKEN_<ORG>`, for both the `--once` go/no-go run and the standing run. The GitLab arm (`deskdProvisionGitLab`) passes no token, only the API base |
| `cmd/cellctl/git.go` (`gitlabCredArgs`) | forwards the path of a file: on a GitLab cell, the boot fetch and the check-time `ls-remote` give `git` an inline credential helper that reads the cell's hand-provisioned `deskd` read-token file, named by `DESKD_GITLAB_TOKEN_FILE`; it is never written to git config. Unlike the `deskgit` and `deskwt` helpers, it is set under the plain `credential.helper` key, not a host-scoped one, so it answers whatever host that `git` run asks |
| `cmd/scanloop/monitor.go` (`monitorArgs`) | forwards the path of a file: the poller child gets one `--token-file OWNER=PATH` per GitHub owner in scope, naming the running role's installation token cache as resolved through `ResolveRoleCredential`. A GitLab owner's custody file is not handed to the poller |
| `cmd/deskgit/exec.go` (`credentialSupply`) | forwards: on `deskgit push --as <role>` the role's installation token (from `GitHubRoleTokenForDestinations`) goes into the `git` child's environment as `DESKGIT_TOKEN`, answered by an ephemeral credential helper that responds only to an https request for `github.com` and is removed after the call. `deskgit`'s fetch runs in process and starts no `git` child |
| `cmd/deskwt/roleinit.go`, `cmd/deskwt/rolefetch.go` | forwards the path of a file: each resolves the role credential through `ResolveRoleCredential` and gives `git` a host-scoped credential helper (`deskkit.AppTokenHelper`) that reads that token file. Role init writes the helper into the worktree's own git config, so every later `git` there authenticates with it; role fetch passes it with `-c` for one `git` run |
| `cmd/deskreconcile/reconcile.go` | hands `statusgen` no credential it would use: an operator-given `--token-file` is still passed on, and `statusgen reconcile` says that it does not use it |
| `statusgen/forge/forge.go` (outside `tools/desk`) | `statusgen` holds no token and starts no `gh`: it starts `deskread` and `deskgit` from its own folder, and each of them resolves its role's credential itself. In a CI job `deskread` reads with the job's own token, from the one variable `cmd/deskread/ci.go` names |

`TestCredentialImportConfinement` (internal/credential) holds the boundary: only `deskkit` and
`cmd/desktoken` may import the provider, only three named functions may run an operation, and
the provider may import nothing from the desk module.

#### Role→App binding — running fewer Apps than roles

`desktoken` otherwise keys every credential lookup on the **role** name: role `reviewer` reads
`reviewer-app.pem`, `REVIEWER_APP_ID` and `REVIEWER_INSTALL_ID`. A deployment that runs fewer
Apps than roles — the recommended **two-App tier** is one App that reads and one that writes —
therefore has no supported layout but six copies or six symlinks of two keys.

One optional binding removes that. In `apps.env` (or the environment), one line per role:

```
REVIEWER_APP=<app-name>
```

`<app-name>` is the **stem** of the key file (`<app-name>.pem`) and the **prefix** of the App-ID
and install-ID keys (`<APP_NAME>_APP_ID`, `<APP_NAME>_INSTALL_ID`, upper-cased with `-`→`_`).
So `REVIEWER_APP=acme-act` makes the reviewer role mint from `acme-act.pem` / `ACME_ACT_APP_ID`
/ `ACME_ACT_INSTALL_ID`, and a second role bound to the same `acme-act` mints the same key.

**Default.** Absent, `<app-name>` is `<role>-app` — byte-identical to the layout above
(`reviewer-app` → `reviewer-app.pem`, `REVIEWER_APP_ID`, `REVIEWER_INSTALL_ID`), so an
unconfigured deployment resolves exactly the files it always did.

**Precedence.** The binding resolves environment first, then `apps.env`, like the App ID and
install ID it parameterises; `<PREFIX>_PEM` / `<PREFIX>_TOKEN` still override an individual file.
`desktoken --version` prints the effective bindings on one `bindings=` line, `role=app-name` per
role, so the resolution is visible without minting.

**The seventh role: `cell-issues`.** `desktoken` mints one App identity outside the six desk
roles above: `cell-issues`, the house's write-issues App (`issues:write` + `metadata:read`
only). It resolves through the exact same role→App machinery as every other role — unbound,
`cell-issues-app.pem` / `CELL_ISSUES_APP_ID` / `CELL_ISSUES_INSTALL_ID_<ORG>`; bound via
`CELL_ISSUES_APP=<app-name>`, `<APP_NAME>_APP_ID` / `<APP_NAME>_INSTALL_ID` — but it is never a
loop's default: no entry in the loop→role table resolves to it (`deskkit.LoopTokenRoles`), so a
desk window acts as it only on an explicit by-name selection, never because of which window it
is running in.

**A two-App deployment is two keys and six bindings, never six keys.** The binding decides which
key a role mints with; it is one of two independent layers. The other is the roster's `role=slug`
binding in `ASSAY_TRUSTED_BOT_SLUGS`, which decides which `<slug>[bot]` login the **trust gate**
accepts for that role — and the two must agree: a key that mints for an App whose `[bot]` login
the roster does not bind to the posting role is refused by that gate, not silently accepted.

#### `desktoken coverage <role>` — which repos a role's App sees

`desktoken coverage <role> [--repo <slug>] [--json]` answers the question a coordinator
otherwise hand-writes a JWT probe for before a roster flip or cross-org dispatch: *does
role X's App see repo Y?* It is **read-only** on the forge and on disk. It signs the same
App JWT the mint path signs, lists every installation of the role's App, mints a token per
installation **into memory only**, and pages each installation's repositories — then prints
the answer instead of discarding it. It writes **no** token cache and **no** `.perms`
sidecar (a cache written under an enumeration would shadow the next real mint's permission
view — the masking `--fresh` exists to undo), and it prints **no** token or JWT; the audit
line records only role, installation count, repository count, filter and result. Output is
one block per installation, in stable order by account login —
`installation <id> account=<login> type=<Org|User> selection=<all|selected> repos=<n>`
followed by one indented `<owner/name>` line per repository, sorted. `--repo <slug>` prints
only the installation that sees that repository and exits **0** if one does, **5** if none;
the slug is matched on `owner/name`, so a same-named repository under a different owner does
not match. A repository page whose read fails is exit **6** naming the installation — never
a short list presented as complete (could-not-check is not "not covered"). `--json` emits
the same enumeration as one object: `{"installations":[{"id":…,"account":…,"type":…,
"selection":…,"repos":["owner/name",…]}]}`. GitHub-only: `--forge gitlab` is refused with
exit 5 — a GitLab PAT has no installation to enumerate.

### Version check (stale-binary detection)

Every tool with a `--version` flag reports its embedded stamp in one shape:

```bash
/opt/desk-tools/bin/deskboard --version     # deskboard sourceSHA=<sha> builtAt=<ts>
```

A **STALE signal** means the `tools/desk` tree at the installed binary's `sourceSHA`
differs from the `tools/desk` tree at `origin/main` (`staleState`, `cmd/deskboard/main.go`).

**How the signal surfaces depends on the output mode, and the default is not the banner:**

- **default (JSON)** — the path the loops consume — writes *nothing* to stderr. The signal
  rides in the JSON header as `stale` (bool) and `staleDetail` (string).
- **`--table`** — the human path — additionally prints the STALE banner to stderr
  (`printBanners`, "--table path only").

So a boot step must read the `stale` header field from the JSON; grepping stderr for a
banner finds nothing on the default path.

**Three states, and `stale` fails closed (#236).** `stale` used to report `false` when
the check could not run at all, with `staleDetail` saying "drift not assessable" — the
boolean and its own detail line contradicting each other, on the field the guidance
names as authoritative. A fail-open on a drift detector is the one answer it must never
give. The header now carries `staleState` beside it:

| `staleState` | `stale` | Meaning |
|---|---|---|
| `in-sync` | `false` | checked: the installed tree matches `origin/main` |
| `drift` | `true` | checked: they differ (banner `STALE:`). `staleDetail` carries the remedy: reinstall only when the install is behind the pin, move the pin when it is ahead, and neither when the two have no release order |
| `not-applicable` | `false` | unpinned `go run`: there is no installed binary that *could* drift. A statement about the world, not a failed measurement — and it stays quiet, because alarming on every developer run is how a signal gets ignored |
| `unknown` | **`true`** | **COULD-NOT-CHECK** — git unavailable or refs missing. Reported as stale, with banner `STALE-UNKNOWN:`, because an unverifiable drift check is not evidence of freshness |

To check by hand — this mirrors what `staleState` actually does. Prefer the `stale` header
field; this block is for when you only have a shell:

```bash
INSTALLED=$(/opt/desk-tools/bin/deskboard --version 2>&1 | sed -n 's/.*sourceSHA=\([^ ]*\).*/\1/p')
git fetch -q --no-tags origin main
if [ "$INSTALLED" = unpinned ]; then
  echo "unpinned build — no install to drift from"
elif [ "$(git rev-parse "${INSTALLED}:tools/desk")" != "$(git rev-parse origin/main:tools/desk)" ]; then
  echo "STALE: installed $INSTALLED — re-run sudo make desk-install"
fi
```

**The braces around `${INSTALLED}` are load-bearing in zsh, which is the shell the desk
runs.** Written `"$INSTALLED:tools/desk"`, zsh parses the `:t` as the *parameter modifier*
`:t` (tail) even inside double quotes, so the expansion becomes `<sha>ools/desk`,
`git rev-parse` errors, the left side is empty, and the comparison never matches — the
block then prints STALE on **every** run, drift or not, and can never report "current".
Verified in `zsh` both directions with `${INSTALLED}`: identical trees print nothing,
a genuinely divergent `origin/main` prints STALE. `bash` is unaffected either way.

Four things a hand-rolled check has to get right, each of which a naive version gets wrong:

- `--version` prints `deskboard sourceSHA=<sha> builtAt=<ts>`, so field 2 is the whole
  `sourceSHA=<sha>` token — the value must be split off the `=`, not taken with
  `awk '{print $2}'`.
- The embedded `SourceSHA` is a **commit** sha (`Makefile`, `git rev-parse --short HEAD`),
  so it must be resolved to a tree with `<sha>:tools/desk` before comparing. Comparing it
  directly against a tree object id compares two different object types and never matches.
- The comparison is against **`origin/main`**, not local `HEAD` — a branch merely ahead of
  or behind main is not drift.
- An unpinned build reports `sourceSHA=unpinned` (`internal/deskkit/version.go`), which is
  not a rev — `git rev-parse unpinned:tools/desk` fails and a check without the guard line
  above would call it STALE, the opposite of the tool's own answer ("no install to drift
  from"). Short-circuit it.

### Kill switch and stop flags

Arm and disarm are file operations under `~/.config/assay/`; the flag semantics,
the `HEARTBEAT` dead-man lease, and the full precedence chain
(`DISABLED` > `STOP` > `STOP.cell.<cell>` > `STOP.<name>` = `STOP.cell.<cell>.<name>`)
are specified once in
[Runtime state](#runtime-state-not-created-by-this-repo) above.

```bash
touch ~/.config/assay/DISABLED                        # arm — every tool exits 3
echo "maintenance window" > ~/.config/assay/DISABLED  # optional reason (first line shown)
rm ~/.config/assay/DISABLED                           # disarm
export DESK_TOOLS_DISABLED=1                               # env-var arm (same effect)
```

`Guard` writes a `result=disabled` audit line on every refusal while armed, and one
`kill-switch disarmed (DISABLED cleared)` line on the first invocation after the file is
removed — so a disarm is visible after the fact rather than silent. The flag file lives in
an agent-writable directory: it stops a faithful runaway loop, which is the incident class
it exists for, not an adversarial one.

### Rollback

Remove the installed binaries and the pre-push shim:

```bash
sudo rm -rf /opt/desk-tools          # every installed desk tool
rm .githooks/pre-push                # the deskpushguard shim (only if you installed it here)
```

After rollback, loops fall back to their documented raw-command fallback paths (each skill
lists them for exits 3/5/6). Consumer repos that grant `Bash(/opt/desk-tools/bin/…)` allow
rules keep those rules; with nothing installed at the path they are inert, and they are
managed in the consumer repo, not here.

### Hotfix overlay — a local, expiring, root-owned override of one pinned tool

A pinned install is the only supported way to run desk tools. When a fix has merged to
`main` but the next release is not cut yet, an operator can run that one commit's build of a
tool locally, for a few days, without touching the pinned install or the release path:

```bash
cellctl hotfix install deskboard --source <40-hex sha> --dry-run   # no sudo (refused as root): source rule + full eligibility diff vs the pin; no build
sudo cellctl hotfix install deskboard --source <40-hex sha> [--ttl 72h] [--ack "<why>"]
cellctl hotfix status                                              # each entry and whether it is valid
sudo cellctl hotfix clear [<tool>...]
```

Per the driver's ruling, four things are compiled in and settable by no flag, environment
variable or file: install needs `sudo`; the hotfix files are root-owned and every deciding
layer (shim generation, the binary's own check, `deskboot`) refuses one that is not, each by
its own owner check (the board header reads no owner of its own: it runs inside a binary whose
own check has already passed); only a commit already on `main` qualifies (source rule
`merged-main`, decided against the forge, never against a local ref); and a hotfix lives
3 days by default and never more than 7 (`--ttl` above the ceiling is refused).

**What install does.** It clones the one compiled-in public repository at the given commit,
builds as the invoking user (never as root) with a build environment set from scratch (nothing
the caller exports reaches it: a fresh module cache, `GOFLAGS=-mod=readonly`, the default
proxy and checksum database, local toolchain only, the Go version the commit's release
workflow declares), checks the staged binary prints exactly the stamp
`<pin>+hotfix-<sha12>`, and installs it root-owned into the overlay directory
(`/opt/desk-tools/hotfix`, beside the pinned `/opt/desk-tools/bin`) with a manifest entry
recording the source, the base pin, build and expiry times, the source rule, the Go version,
`go.sum`'s digest, the installer and the binary's sha256. A commit whose diff against the pin
touches a schema or migration directory, a permission or role-binding definition, an on-disk
record format, or the hotfix machinery itself is refused as `hotfix-ineligible`. `cellctl` and
`deskboot` are never hotfix targets: they install, select and refuse hotfixes, so they always
run the pinned release's code. The overlay is not supported on Windows.

**`statusgen` is hotfixed on its own.** `statusgen` is released and pinned apart from the desk
tools (its own `statusgen` line in `.assay-versions`), so `cellctl hotfix install statusgen`
takes no other tool in the same call (a mixed install is refused). Its hotfix is built from the
`statusgen` module at the commit, stamped `<statusgen pin>+hotfix-<sha12>`, and every layer
below compares it against the `statusgen` pin line, never the `desk-tools` one: moving
`statusgen`'s pin retires it, moving `desk-tools`' pin does not. A checkout with no `statusgen`
line cannot prove such a hotfix and refuses it; unlike the desk tools, `statusgen`'s own check
never falls back to asking the pinned install for its `--version`, so outside a checkout that
pins it a `statusgen` hotfix is could-not-check. `statusgen` is its own Go module, so it carries
its own copy of the layer-2 start-up check (`statusgen/hotfixself.go`); a parity test holds its
ruled values, phrases and paths equal to the desk tools' copy, and both copies are on the
`hotfix-ineligible` list.

**Four layers, each deciding on its own signal.**

| Layer | Where | What it does |
|---|---|---|
| 1 | `cellctl` shim generation (`cellctl desk`, `cellctl up`) | points a tool's shim at the overlay only for a valid entry: root-owned, sha256 matches, base pin equals the worktree's `desk-tools` pin, unexpired, within the ceiling, the ruled source rule; otherwise the shim names the pinned binary and prints a `NOTICE` saying why |
| 2 | the hotfix binary's own start-up check | every binary stamped `+hotfix-`, wherever it runs from, re-checks on its own code (not the shim's or the boot's) the root ownership of the overlay, its `bin`, its manifest and the running file, the file's sha256 and stamp against the manifest entry, the recorded source rule, expiry, ceiling and pin, then runs the shim's pinned fallback instead when any fails. A stamped copy outside the overlay, or an overlay that `DESK_TOOLS_HOTFIX` redirects, has no root-owned entry matching it and is refused; an unstamped binary under the overlay that variable names, or under the compiled-in `/opt/desk-tools/hotfix`, is refused too. Only install's own staging file (`.<tool>.staging-<n>` directly in the overlay's `bin`, run once before its manifest entry exists) skips the manifest, entry, digest, stamp and source-rule checks; its owner checks, expiry, ceiling and pin still apply. It makes no network call: the forge decision is the install's and layer 3's |
| 3 | `deskboot` step 10, `binary-pin` | classifies every shim in the cell by the path it execs (never by what the binary prints), prints `running hotfix <tag> over pin <pin> (source <sha>, expires <time>)` even under `--quiet`, and refuses with exit 6 (`hotfix outlived its pin`, `hotfix expired`, `hotfix overlay not root-owned`, `hotfix exceeds the ruled ceiling`, `hotfix source not on main`, `shim target outside the pinned and hotfix dirs`) when any hotfix cannot be proven; with none it prints `all pinned (<pin>)` |
| 4 | `deskboard`'s header, and `statusgen`'s version gate | the board header carries `HOTFIX: desk-tools <tag> over pin <pin> (expires <time>)` on every read, so a hotfix is never a silent pin; a hotfix whose base is not the checkout's pin, or that has expired, reads as drift and leaves the board blind exactly as any other drift. `statusgen` gates a `vX.Y.Z+hotfix-<sha12>` tag exactly as its base `vX.Y.Z`, so a hotfix of an old release never passes as the latest |

**What retires a hotfix.** Any of: the worktree's `desk-tools` pin moves off the hotfix's base
(a release carried the fix, or the repo re-pinned), the expiry passes, the forge no longer
reports the source on `main`, the files stop being root-owned or stop matching the manifest,
or `sudo cellctl hotfix clear`. A retired entry is inert at once: layer 3 refuses it on every
one of these, and layer 2 on all but the forge one (it makes no network call, so a source that
left `main` is refused at the next boot, not at the tool's start). Its shim returns to the pinned binary at the next shim generation (`cellctl desk` or
`cellctl up`); `deskboot` keeps refusing until then.

**One pinned directory per window.** The pinned directory defaults to `/opt/desk-tools/bin`
and is moved with `DESK_TOOLS_BIN`, read from the launching shell or the cell config
(a scrubbed cell ignores the launching shell's value).
`cellctl` generates the shims against that value and exports the same value into the window
it launches, so layer 3 reads the directory the shims were made for. A shim aimed outside the
pinned and hotfix directories, in a cell with no hotfix, is refused with a remedy that names
this window's `DESK_TOOLS_BIN` and asks for a relaunch so the shims regenerate; it never
points at `hotfix clear`. The release pipeline, `make desk-install`
and its sha256 refusal, and `.assay-versions` are unchanged: an overlay never enters the pinned
install, a release, or CI.

**Residual risks (stated, not closed).**

- The shim files and `PATH` are operator-writable. An operator who rewrites a shim, or puts a
  binary of their own earlier on `PATH`, is not prevented: the next `deskboot` run detects a
  shim aimed outside the pinned and hotfix directories, and anything stamped `+hotfix-` is
  named on the board, but a binary outside both directories is not a hotfix and is only as
  trustworthy as the operator who placed it.
- The build runs as the invoking operator account, so a compromised operator account can
  influence the build inputs it controls (the Go toolchain on its `PATH`, `--go <path>`); the
  Go version and `go.sum` digest are recorded in the manifest for review, not re-derived by a
  second builder.
- A writer with root is out of scope: root can edit the manifest and binary together.
- A scrubbed cell's window is composed from a fixed allowlist that carries neither the cell
  marker (`ASSAY_CELL`) nor `DESK_TOOLS_BIN`, so layer 3 there finds no cell shim directory and
  reports `all pinned (no cell shim directory ...)` without classifying the shims. Layers 1, 2
  and 4 still apply. Adding the two keys to the allowlist changes the scrubbed-cell contract
  and its shell parity, and is left to that contract's own change.
- CI and `make` targets never see an overlay and are not checked by it; a gate that must refuse
  a hotfix refuses the stamp itself (the `statusgen` version gate reads it as its base release).

### Hotfix cut — shipping an urgent fix as the next plain patch

The overlay above bridges one machine for a few days. The release is what ships the fix to
everyone, and it retires the overlay. A hotfix is cut as the **next plain patch release**
through the existing release path: no separate lane, no suffixed tag, no skipped check. For
one urgent fix, in this order:

1. **The fix is merged to `main`, and `main` is green** at the commit that will be tagged. The
   fix's PR carries its `changelog/` fragment as usual; the release refuses to cut with nothing
   to aggregate.
2. **Optional: bridge one machine with the overlay** while the release is cut:

   ```bash
   cellctl hotfix install <tool> --source <40-hex merged sha> --dry-run   # no sudo: source rule + eligibility vs the pin; builds nothing
   sudo cellctl hotfix install <tool> --source <40-hex merged sha>
   ```

   The entry expires (72h by default, never more than 168h) and a shim points at it only from
   the next `cellctl desk` / `cellctl up`. It never replaces the release; skip this step when
   the fix can wait for the cut.
3. **Cut the next plain `vX.Y.Z` patch** with the `release` workflow's manual dispatch. Between
   releases `main` already carries the next patch version, so that is the version to name. Run
   it with `dry_run` set to `true` explicitly first (the input defaults to `false`), then, after
   a green dry run, the real cut with the same version. Both runs wait for approval on the
   `release` environment, and both dispatches and both approvals are the driver's. The
   [`cut-release`](../../plugins/assay/skills/cut-release/SKILL.md) skill holds the full order,
   including how to confirm the dry run cut no tag.
4. **Move every pin to the new release in one re-pin change** per repository, linking the fix:
   `plugins/assay/paired-versions.yaml` here (checked by `make paired-versions`) and each
   consumer's `.assay-versions` (checked by `deskpins --check`). Every sha256 comes from the
   published release's `checksums.txt`; never pin a partial set.
5. **Install the new pins** on each machine, by the same human act as any install
   ([Install / upgrade](#install--upgrade), or `deskinstall --manifest <re-pinned manifest>
   --dest <dir>`).
6. **Clear the overlay:** `sudo cellctl hotfix clear`. Moving the pin has already retired any
   hotfix built over the old pin: `deskboot` refuses it with `hotfix outlived its pin` until
   the next `cellctl desk` / `cellctl up` points its shim back at the pinned binary. The clear
   removes the inert entry and its binary.

**Cost.** A cut is about an hour of wall time, of which the approval wait is a minor part.
A fix that cannot wait that long is what step 2 is for.

### Guard, the two meters, and repo scope

Every tool in the [Tool reference](#tool-reference) table calls `deskkit.Guard()` first
(C-6) and writes exactly one audit line
(C-5); exit codes are `0` ok/noop · `3` disabled · `4` rate-limited · `5` refused ·
`6` unverifiable. **Four** do not call `Guard()`, each for a stated reason — and those four
are the whole exemption set, verified per-tool against the source. Three are ordinary
exemptions: `writeguard` and `muhar` are local diagnostics that make no outward write, and
the CI gate (`desksourceguard`) runs in GitHub
Actions, not in a desk session. The fourth, `deskpushguard`, is the deliberate inversion — it
skips `Guard` because an armed kill switch must not stop it (a halted desk still must not
orphan commits by pushing to a merged branch), and it fails **OPEN**, allowing the push on
any ambiguity or error.

`clusterguard` calls `Guard()` like the rest, but reads the answer in one direction only: an
armed flag makes it refuse (exit 3), never pass through. See
[clusterguard — the cluster-CLI exec boundary](#clusterguard--the-cluster-cli-exec-boundary)
for why a refusal-guard that honoured `DISABLED` the ordinary way would fail open.

**"Rate-limited" now means two meters, not one** (#213, closing #209 — the table in
#1169 predated this and said only "10/hr"):

- **The write budget** — now **two conjunctive tiers**, both per tool per rolling hour
  (#439): `RateLimitPerPRPerHour` = **20 per PR/issue** (raised 10→20 by PR #1053,
  2026-08-14 — a supervised-drain loosening, not a re-measurement) and `RateLimitPerRepoPerHour` =
  **100 per repo**. Both must admit the write. The per-PR tier is the old
  `RateLimitPerHour` number re-scoped, so one runaway agent on PR #431 can no longer
  starve PR #424; the per-repo tier keeps a fleet of agents spread across many PRs from
  collectively flooding one repo. Only results that **may have reached the remote** charge
  either (`ok`, `unverifiable`, and anything unclassified, failing closed). A `refused` no
  longer charges: a body-check or guard refusal is a local reject with no amplification to
  cap. Neither do `noop`, `ratelimited` or `disabled`.

  **A missing scope narrows the budget; it never removes one.** A write that *records* no
  PR number (`deskevidence`'s branch commits, a `deskrelease` cut) lands in the repo's
  **unnumbered bucket**, capped at the same 20 — not waved through to the 100. A call site
  with no repo at all falls back to a **tool-wide** budget, also at 20, which is exactly the
  retired single-tier behaviour. The first draft of the two tiers skipped a tier per missing
  field instead, which silently moved three live write paths from 10/hr to 100/hr and left
  `deskrelease` bounded only by the breaker — and the breaker counts *consecutive
  non-progress*, so a run of successful releases never trips it.

  **The bucket a gate reads must be the bucket its writes land in.** Narrowing a scope is
  not enough on its own: a gate can be aimed at a bucket the call site never fills, which
  reads like a tight cap and enforces nothing. `deskpr create` is the case that proved it —
  it gated on the unnumbered bucket while auditing every success with the *real number of
  the PR it had just created*, so no successful create could land in the bucket its own gate
  counted. It ran at 100/hr behind a comment claiming 10, and the meter was inverted: ten
  *failed* creates (which record no number) locked the tool out for an hour while
  ninety-nine successes did not move it.

  `deskpr create` gates on `AllowPRCreate`: new PR attempts are counted across
  the repository, including their created PR numbers and uncertain outcomes.
  Updates and body edits have their own per-PR budgets and do not consume this
  20/hour creation counter. All verbs still share the aggregate 100/hour ceiling.
  Legacy missing or unknown verbs count conservatively rather than opening an
  unmetered lane. Other new-object call sites retain `AllowWriteRepoWide`.

  **The cap values are pinned by test** (`TestCapValuesArePinned`). Every other test seeds
  by reading the constant the code reads, so raising 10 → 20 was green across the whole
  suite; the numbers are policy, and changing one now fails loudly and wants its throughput
  argument updated alongside.
- **The circuit breaker** — `BreakerTrip` = **5 consecutive non-progress attempts**
  (`refused` / `noop`) opens it for `BreakerCooldown` = **15 minutes**, measured from the
  most recent such attempt. `ok` / `unverifiable` reset it. **Scoped to the same
  (repo, PR) bucket as the per-PR budget** (#447: the 2026-08-06 outage — one PR's
  oversized-body refusal loop halted every desk write on three repos): a run on
  `repo#392` blocks `repo#392` only, and its cooldown clock is its own — an unrelated
  refusal elsewhere neither trips it nor extends it. A **tool-wide backstop** trips at
  `BreakerBackstopTrip` = **20** consecutive non-progress attempts across all targets
  (the storm spread too thin to form any per-target run), and its refusal names the
  run's members so a blameless blocked caller can attribute the stall instead of being
  told to "fix the input".

Both meters are immune to their own output, which is the property the single counter
lacked: a `ratelimited` line is invisible to both, so retries append only inert lines and
both clocks run down monotonically. Exit 4 comes from either gate and the message says
which; read the `retry-after:`, sleep it ONCE, attempt ONCE — never arm a poll loop.

Configuration reference — every variable, its level, its format and what UNSET means:
**`docs/roster-configuration.md`**.

**Repo scope is one CONFIGURED set, shared by every tool** (`internal/deskkit/config.go` +
`internal/deskkit/rosterconfig.go`, `ASSAY_ALLOWED_REPOS`; C-4). It is adopter configuration,
but configuration read from **outside every ref the tools evaluate** — a repository/organization
Actions variable, or the config-home file — so no flag, no PR-supplied input and no environment
read on the write path can widen it, and an UNSET set refuses every repo rather than admitting
them all. The effective set is echoed on every run, so a widening appears in run output and CI
history. There is no narrower write scope: the outward-writing tools gate on the same
`IsAllowedRepo` as the read-only boards.

An `ASSAY_ALLOWED_REPOS` entry is either explicit (`owner/name[:ci|:no-ci][:public|:private|:internal]`)
or a bare **PATTERN** `owner/*` (generalised to configuration): a pattern admits
every current *and future* repo under that owner to `IsAllowedRepo` with no further entry
required — this is how an operator reproduces the org-default write scope this brief
originally shipped as a compiled-in `owner/*` census. That census enumerated only a
subset of the owner's repositories, so a newly-created repo was invisible to the tools
the day it was created. A pattern carries **no** ci/visibility policy: it widens
`IsAllowedRepo` alone.

- `CIRequired` / `RepoVisibility` / `VisibilityDrift` / `AllowedRepos()` all read the
  **explicit** entries only — a repo matched only by a pattern reads as CI-required and
  visibility-UNKNOWN (both fail-closed) until an explicit entry states otherwise.
- `AllowedRepos()` never returns a pattern element — every caller passes each element to
  `gh api repos/<repo>`, so an `owner/*` slug there is a live break (C-10 fails the whole
  board run), not a cosmetic one. Patterns are display-only, in `AllowedRepoScope()`.
- **Writes to a public repo require an explicit `:public` allowed-repos entry, and writes to
  an `internal` repo an explicit `:internal` one** — the public-repo write gate
  (`PublicRepoGate`). The gate ranks exposure private < internal < public (the same rank as
  the verifier cross-repo check) and passes a live read only when the entry's token is not
  `:private` and ranks at least as exposed as the live visibility, so nothing passes that is
  more exposed than its entry states. It therefore also tolerates a `:public` entry on a
  live-internal repo; that is a mislabel, not an equal choice (see below). The authorization
  is REPOSITORY-scoped, decided once by a human out-of-band: a public repo listed as
  `owner/name:public` (an internal repo listed as `owner/name:internal`) is a place the desk
  may write, and every gated write passes on it.
  The gate runs in `deskpr` (create / update / edit), `deskpost` (comment / ready / review),
  `deskreply`, `deskevidence` and `deskrelease cut` — the commands
  `deskkit.PublicRepoGateVerbs` lists and the refusal names. Tracker writes such as
  `deskfile` do not run it. A repo that is absent, matched only by an `owner/*` pattern (patterns carry
  no visibility policy), tagged `:private`, carrying no visibility token, or tagged
  `:internal` on a live-public repo **refuses** (exit 5) with its cause and the remedy in
  the message. `internal` is visible to every
  account on the forge instance, so it is never treated as private: an `:internal` repo is
  risk-classed, self-containment scanned and stamped with the neutral on-behalf-of form
  exactly like a `:public` one. This replaces the former per-item `+1` reaction
  check, which was unsatisfiable for the write that matters most — opening the FIRST pull
  request, which has no issue/PR number yet — and expressed the human decision in the wrong
  unit. A draft PR is inert until a human merges it, so the repository-level decision plus
  the merge gate buy everything the per-item ceremony did; **merge remains the human's.**
  - Both reads are load-bearing at once. The gate reads the **live** visibility from the
    forge AND the **configured** `:public` / `:internal` claim, and the claim must cover the
    live read: a repo flipped to public after the set was written while listed `:private`
    or `:internal` still refuses (the configured claim is less exposed than the live
    read), and a stale roster claim never authorizes a repo the forge reports as more
    exposed than the claim. A live read that fails or returns an unrecognised value is
    **unverifiable** (exit 6, fail closed) — never guessed private.
  - **A `:public` entry on a live-internal repo is a tolerated mislabel.** Earlier versions
    had no `:internal` token, so `:public` was the tag such a repo got. The write gate still
    passes it, because an internal repo's audience is narrower than the entry states, and
    its refusals never name `:public` as an internal repo's remedy. `:internal` is the
    accurate token: a `:public` label on an internal repo is reported as drift by
    `deskboard policydrift`, and it over-ranks the repo as a verifier cross-repo source,
    which ranks the configured visibility alone, so a public tracking repo could then
    publish that repo's binding. Operators with such an entry should change it to
    `:internal`; nothing migrates it.
    `deskpr create --check-remote` surfaces any entry that does not authorize the live
    visibility before a live create. `deskroster` has no check that reads repo visibility
    from the forge, so it does not report such an entry; `deskboard policydrift` reports
    a configured visibility that differs from the forge's.
  - **Migration from the retired sentinel.** The former standing-per-repo authorization —
    a human-maintained opt-out list file under `~/.config/assay/` (respectively
    `$XDG_CONFIG_HOME/assay/`) — is gone: its reader has been removed, so the file no longer
    has any effect. An operator who maintained one moves each `owner/name` line into
    `ASSAY_ALLOWED_REPOS` with the token that matches the repository's live visibility:
    `owner/name:public` for a public repository, `owner/name:internal` for an internal
    one. The tools never wrote, and never deleted,
    that file; it is the operator's to remove.

**The desk writes where it does not watch.** The write gates use `IsAllowedRepo`, which a
pattern widens; every *scan* — `deskboard prs/board/queue/policydrift`, `deskroster`,
`issueboard`, branch-health — iterates `AllowedRepos()`, the **explicit** set only. So a
pattern-matched repo is writable but never appears on a board, in the roster, or in a drift
report: `deskboard policydrift` builds its observed set from `AllowedRepos()`, so its
"observed but not in the allowed set" arm cannot fire and a pattern-only repo is reported as
nothing at all. Only the audit log (`~/.config/assay/audit.jsonl`) records a write to
one. Nothing forces a policy decision for such a repo — the fail-closed defaults are what
stands in, not a prompt. `deskboard policydrift` proves the **explicit** set still matches
the world; it says nothing about repos reachable only through a pattern.

**An explicit entry goes stale from outside this repository**, and no hermetic test can see
it: the other repo adds a `pull_request` workflow, or flips visibility, and the configured
value is wrong with nothing here changing (this is how `example-org/examples` and
`example-org/example-reconciler` went stale on CI, and `medici-finance/assay` on visibility,
back when these were compiled
in). Re-check the test-fixture set this package's own suite asserts against, against the
live API, with:

```bash
cd tools/desk && DESKKIT_LIVE_CENSUS=1 \
  go test ./internal/deskkit/ -run TestCensusMatchesLive -count=1
```

It checks both halves: every fixture row's `CIRequired` against that repo's live `on:`
blocks, and every **public** repo in the org against the fixture (a public repo absent, or
carried at the wrong visibility, fails). Run it whenever a real deployment's
`ASSAY_ALLOWED_REPOS` value changes, or a repo is created in the org it covers. It needs
network and an authenticated `gh`, so it is env-gated and does not run in CI.

The **parsing** it depends on is not env-gated. `internal/deskkit/cicensus_parse_test.go` holds
`workflowTriggersPullRequest` and a hermetic table over every `on:` spelling GitHub accepts —
mapping key, block sequence, inline sequence (quoted and bare), bare scalar, flow mapping,
`pull_request_target`, and the YAML-1.1 `true:` key a round-tripped workflow can carry. Three of
those spellings were missed before #310 R1, all in the fail-open direction: a missed spelling
reads as "no PR CI", which CONFIRMS a `CIRequired: false` row on a repo that does run PR CI.
That table runs in ordinary CI, so the matcher cannot be refactored blind.

A **private review channel is deliberately not part of that configured set.**
It used to be a literal entry compiled into this tree, which meant
the channel's repo name shipped inside every desk binary — the disclosure was the name,
not the comment above it, so stripping prose alone would have changed nothing. Converting
the set to adopter configuration carries that property forward rather than reopening it:
nothing in this source tree names the channel, so there is nothing here to ship. The desks
cannot write to one; sensitive review notes are filed there by a human.

**The allowed-repo set is not the token's scope.** It is a client-side refusal inside these tools, not a
server-side restriction: the minted installation token reaches **every repo in its account**
(`repository_selection: all` on both installations, measured 2026-08-02). A repo in the
installation but not in the configured set is still fully reachable — by a raw `gh api` call, a script,
or any session holding the token. The configured set is what the tools *act on*; the installation is
what they *can reach*. For a blast-radius question the answer is the installation.
See `docs/github-apps-setup.md` § "Actual installation scope".

## deskfile — the issue-filing gate (issue-flow brief 02)

`cmd/deskfile` makes the 2026-08-02 filing-discipline ruling binding instead of remembered:
**dedupe before filing, attach instances to class issues, budget filings.** An issue that
should have been a comment on a class issue never gets minted.

```bash
deskfile new    -R <owner/repo> --title <t> --body-file <f> [--label ...] [--raised-by <role>] [--force-new --reason <r>]
deskfile attach -R <owner/repo> --to <N> --body-file <f> [--kind issue|mr]
deskfile check  -R <owner/repo> --title <t>
```

- **`new`** runs a dedupe search over the repo's OPEN issues first. A candidate at/above the
  match threshold is a **refusal (exit 5)** that prints the candidates, their scores, and the
  exact `deskfile attach` command for the top one. Then the per-session new-issue budget
  (exit 4 over), then `gh issue create`.
- **`attach`** posts the observation as a comment on issue `N` — a class issue or a duplicate
  target. **Never charged to the new-issue budget**: attaching is the motion the gate exists
  to force, so it must never be the path the budget refuses. A CLOSED target refuses (exit 5)
  with reopen-or-new guidance; deskfile has no reopen verb (C-7). One comment
  passes on a closed change: the line `approve <brief> run <digest>` alone, with `--kind mr`,
  with which a verifier confirms its own run on GitLab.
- **`check`** is the dry run: same dedupe, same 0/5 exit, writes nothing. This is the verb
  skills embed in an authoring loop before composing a `new`.

### `--raised-by <role>` — the provenance stamp

`new` takes `--raised-by <role>`, which stamps the label `raised-by:<role>` on the issue it
files. The question it answers is **which loop NOTICED the problem** — not which App posted
it, which is what the issue author already records and is a different fact. Without it the
by-desk issue metric can only report `unattributed`, and the
self-improvement metric has no agent-raised signal to compute from.

**One declared source.** The role vocabulary is not a list in `deskfile`. It is DERIVED from
the roster's role-bindings — the `role=` prefixes on `ASSAY_TRUSTED_BOT_SLUGS`, already the
only place a desk role exists (`deskkit/raisedby.go`, `RaisedByRoles`). A role the roster does
not bind is **refused (exit 5)** with the bound set printed. That refusal is the one raised-by
condition that stops a filing, and it is a caller error with a fix in hand: stamping an
unbound role would mint a metric category nothing else will ever populate.

Note the consequence for the strings: the roles are the ROSTER's names (`reviewer`,
`verifier`, `worker`, `issue-loop`, `intake-loop`, `desk`), **not** the skill file names
(`review-desk`, `verify-desk`, `worker-desk`, `intake-desk`). The skills' own
`--raised-by` instructions are copies, and `raisedbyskills_test.go` diffs them against the
roster so a skill naming an unbound role fails in CI rather than at exit 5 mid-filing.

**The stamp never blocks the filing.** `raised-by:` is a metric annotation, not a safety gate,
and the labels do not exist in any repo yet — 0 of 421 issues on the home repo carried one when
this shipped. A hard gate against an already-drifted corpus reds everything on day one and
teaches the fleet to route around the verb; the precedent is `statusgen`,
which shipped its reconciliation of status cells at NOTICE severity for exactly that reason. So there are
**four outcomes**, three of which file the issue anyway and are distinguished on the audit
line:

| audit token | condition | what the issue reads as |
|---|---|---|
| `raised-by=<role>` | the label exists on the repo and was applied | stamped |
| `raised-by=UNSTAMPED:not-requested` | no `--raised-by` was given | **unknown** |
| `raised-by=UNSTAMPED:label-missing` | the role is valid, the repo has no such label | **unknown** |
| `raised-by=UNSTAMPED:could-not-check` | the label-existence probe went unanswered | **unknown** |

Each of the three unstamped outcomes prints a NOTICE, and the `label-missing` one prints the
exact one-off `gh label create` command. They are kept distinct because they need different
remedies — create the label, pass the flag, or investigate an outage — and a caller told
"create the label" during an API outage creates one that already exists and is still not
stamped.

**Why the label is probed before it is applied.** `gh issue create --label <missing>` fails
outright, so applying an unverified stamp would convert a missing metric label into a lost
filing — the annotation taking down the thing it annotates. deskfile does **not** create the
label itself: its mutating vocabulary is `issue create` and `issue comment`, and widening it
to `label create` for a metric is not a trade this tool makes. The labels are a one-off
human/admin action per repo, provisioned at adoption by the `create-labels` primitive
(`docs/adopting-assay.md`, CORE §3), which is the canonical list of the six `raised-by:*`
labels alongside `review-request`.

**UNKNOWN IS NOT "HUMAN-RAISED".** This is the load-bearing reading rule, and it belongs to
the consumer as much as to this tool. An unstamped issue is an issue whose provenance was
never recorded; a human-raised issue is a claim about who raised it. `deskkit.RaisedByOf`
returns three states — `stamped` / `unknown` / `indeterminate` (two conflicting `raised-by:`
labels, or one with an empty role) — with **unknown as the zero value**, so a consumer that
forgets to handle the state gets the non-answer rather than an answer. Two stamps is not
"pick the first"; it is a could-not-check.

**Backfill is a judgement, not a mechanical consequence.** The standing corpus is unstamped
and stays that way: nothing here bulk-labels history, and the count is reported rather than
silently absorbed. The measured backfill number and the decision behind it are recorded
in the operator's methodology-metrics notes.

**This gate is OPT-IN, not a chokepoint — yet.** Nothing here removes `gh issue create` or
the REST API, so every refusal below binds only a caller that chose to call `deskfile`.
Wiring the skills so that filing goes through it is **issue-flow brief 07**; until that
lands, read "gate" as "an available gated path", not as enforcement.

**Fail-closed direction.** A dedupe-search API failure makes `new` **exit 6, not proceed** —
minting a possibly-duplicate issue is the expensive error, and absence of duplicates cannot
be inferred from an unanswered search. So does a search that answers with **nothing at all**
(exit 0, empty stdout): a real `gh --json` prints `[]`, and "the search produced nothing"
must never read as "no duplicates exist". A title that normalises to **no scorable tokens**
(only stopwords, single characters or punctuation) refuses too — it could never match any
candidate, so passing it would be a free bypass of the matcher.

`--force-new --reason <r>` is the stated escape hatch for urgent filings during an outage: it
skips the search, requires a non-empty reason, and writes that reason into the audit line.
**The hatch stays usable during the outage it exists for**: a `new` that failed before the
`gh issue create` call — search outage, unreadable `--body-file` — sent nothing and therefore
charges no session budget. Only a create that was actually invoked charges, including one
whose outcome could not be confirmed (that one may have minted an issue, so not charging it
would be fail-open).

**The dedupe query is built from tokens, never the raw title.** The title is caller text on
its way into GitHub's search *query language*, where `word:value` is a qualifier. Desk titles
routinely carry colons ("bugs-gc: prune closed-issue files"), and a rescoped search returns a
candidate set without the duplicate in it — which reads to the gate as "no duplicate exists".
Normalised tokens are `[a-z0-9]` runs only, so nothing in a title can rescope the search.

**Remote text is sanitized at ingest.** Two repos in the fixed set are PUBLIC, so issue
titles are authored by arbitrary external users; candidate titles/URLs, `issue view`
state/URL, and `gh`'s own stderr all pass through `deskkit.StripControl` as they enter, not
at each print site. A crafted title cannot carry `ESC[K` / `CR` into an operator's terminal
or an agent's context.

**`check` audits as `dryrun`, and that is load-bearing.** `check` finding a duplicate is the
verb *working*, but it exits 5 — and an audit line saying `refused` is non-progress to
deskkit's breaker and, when a search outage makes it `unverifiable`, a charged write to
deskkit's budget. Both readings are wrong for a verb that writes nothing: a run of correct
dedupe hits opened a breaker against `attach` (the exact motion the refusal message names),
and `RateLimitPerPRPerHour` unanswered searches spent the repo's outward-**write** budget with
no write ever attempted. `check` performs no outward write on any path — deskkit's stated
precondition for `ResultDryRun` — and that result is invisible to both meters.

#454 scoped the primary breaker to the `(repo, PR)` bucket, which independently
separates `check` (no issue number) from `attach` (numbered). The `dryrun` result is still
what keeps `check` off `checkBreakerBackstop`, the tool-wide stop at
`BreakerBackstopTrip` consecutive non-progress lines, and off the write budget entirely.

`new`'s refusals still feed the breaker, and deliberately: `new` is a write verb that asked to
write and was told no. Following the guidance defuses it indefinitely — an `attach` succeeds,
which resets the run, so refuse-then-attach can repeat forever. No per-verb breaker exemption
is carved for `attach`: that is exactly the "call site opts out of a budget" shape
#439 removed from `ratelimit.go`, and after #454 it is not needed.

**The matcher prints its score.** Jaccard over normalised, stop-worded title tokens, plus a
small boost when the candidate carries the `class` label (a class issue is the canonical
collector for its instances, so a moderate match against one should redirect to attach). The
boost cannot manufacture a match from zero token overlap. Deliberately simple: for this gate
the human-audit trail is worth more than matcher cleverness.

**The new-issue budget is NEW accounting, not the C-5 limiter.** `RateLimitPerPRPerHour` has
no session dimension and no 24h window, so it cannot express "3 new issues per session per
rolling 24h". deskfile computes its own count over the audit log's `sessionTag` + `tool` +
`verb` + `repo` fields; `attach` lines never count. Both meters apply to `new` — this budget
AND the ordinary outward-write budget, which for `new` uses `AllowWriteRepoWide` (a create's
number cannot be known in advance, the #439 lesson).

**The tag is the FILING agent's, not the dispatcher's.** `deskkit.SessionTag()` reads
`$DESK_SESSION` ahead of the harness's own session id, because a dispatched agent is a child
process and inherits that id verbatim — every agent in a fan-out reports the dispatcher's.
Keyed on the inherited id the budget would cover the whole fan-out rather than an agent: the
first agent to file three would exhaust every sibling's, and the rest would be refused having
filed nothing. Each agent gets its own 3; the cap itself is unchanged, so being dispatched
alongside others buys no agent a larger budget.

Rotating the session id does reset the bucket — a new session is a new session — but
**every `new` audit line records the sessionTag it charged**, so rotating to buy budget
leaves a trail rather than erasing one. That trace is the control here, not a hard block.
Sessions with no session variable set at all share the single `unknown` bucket (the
conservative direction). deskfile **gates WHETHER and WHERE, never WHO**: the filing identity is the session's own
role App credential, resolved from `$DESK_LOOP` through `desktoken` (the worker App, with a NOTICE,
when no role resolves), never an ambient `gh` login. Repo scope comes from
`deskkit.IsAllowedRepo` — there is no second repo list, and a test parses the sources to
prove it.

### The `### Fork test` block — the decision filing gate

A `needs-decision` label is a claim that the driver has a real choice to make. Without a
check on the SHAPE of the question, `deskfile new` accepts items that hold no choice at all —
a technical question whose only workable answer is already known, or a note that a piece of
work belongs in a different repository — and each one costs the driver a decision slot. This
gate makes the shape binding: a filing labelled `needs-decision` must carry a `### Fork test`
section (any heading level) with these lines, in any order —

```
option: <letter> — <what it is> | works-because: <why this can actually be carried out> | consequence: <what follows if chosen>
option: <letter> — <what it is> | works-because: <...> | consequence: <...>
default: <letter>            (or `default: <letter> — <text>`)
caught-by: <draft-pr | flip | issue-close | nothing> — <which one, e.g. the PR number>
ruled-check: <the search that was run> → <what it returned>
subject: <one line naming what is actually being decided>   (OPTIONAL)
```

**The block's grammar (round 7) is strict and fail-closed, on purpose.** Six rounds of security
review each found one more shape of trailing or embedded content that could be misread as part
of the block — a fence, an indent, a setext heading, a `>`-quote, a second `subject:` line, a
comment — and each round closed the one shape named. Round 7 replaces the boundary-marker list
with three rules that bound the block by its own grammar. Rule 1's strip still models specific
Markdown constructs, so it is the one place a new shape can still matter; the backstop below
covers the case where its reading and a raw reading disagree:

1. **Strip first.** Before anything else runs, every FENCED code block and every HTML comment
   is removed from the whole body, each stripped line replaced with an EMPTY one (never
   deleted — deleting could join whatever came before a strip onto whatever came after it,
   round 7.1, cor-1688-C15/sec-1688-S1 item 3). A fence closes only on a line using the SAME
   delimiter character, AT LEAST as many repetitions as the opener, and under 4 columns of
   indentation (a tab counts as 4) — CommonMark's own closing rule, so a shorter or
   different-character delimiter nested inside a fence is fence CONTENT, never a closer, and
   cannot end the strip early (round 7.1, sec-1688-S1(a)/S1(b)). An HTML comment that never
   closes (no `-->` anywhere after its `<!--`) is blanked from the line that holds the `<!--`
   to the end of the body, wherever on that line the `<!--` sits — at the line's start, after
   other text, after a closed comment on the same line, or indented — since a renderer hides
   an unclosed comment and everything after it (round 7.1, sec-1688-S1 item 2; widened from
   line-start openers only in round 7.3, cor-1688-C18). So a quoted example (heading
   and all) earlier in the body is blanked before the heading search runs, and a `subject:`
   line hidden inside an HTML comment — between two of the block's own real key lines, trailing
   off the last one, or never closed — is blanked before the block is parsed. The strip models
   exactly these two constructs. It does not model everything a renderer or sanitizer may hide
   or show differently (for example raw HTML elements a sanitizer drops, or a `<!--` inside an
   inline code span, which a renderer shows but the strip removes — and, if no `-->` follows
   it, blanks to the end of the body, so a block after it is not found); those are not claimed
   covered by rule 1. Where the strip over-hides, the gate reads less, never more: it fails
   closed.
2. **The heading must be followed DIRECTLY by the block.** Blank lines between the heading and
   the first key line are fine (none are required); anything else — a
   sentence of context, a leftover note — is a MALFORMED block, refused by naming that specific
   problem, never silently treated as an empty one.
3. **The block is the CONTIGUOUS run of key lines that follows.** A key line is
   `<lowercase-key>: <content>` at column zero — no leading whitespace, no bullet, blockquote,
   or emphasis marker, no indentation, nothing before the key name. The run ends at the FIRST
   line that does not match this shape, blank or not, and nothing past that line of the
   STRIPPED body (rule 1) is read as part of the block. A `>`-quoted or bulleted line
   was never a key line to begin with, so it can neither start the block nor extend it — the
   round-5/6 quote and indent exclusions are now a consequence of this one rule rather than a
   dedicated check.

**A backstop, for whatever rule 1's strip still gets wrong (round 7.1, cor-1688-C15/sec-1688-S1).**
Whatever a `subject:` reading above the bounded run computes, it is DISCARDED (treated as no
declared subject) when either holds: the RAW, never-stripped body carries more than one line
matching the `### Fork test` heading pattern anywhere, fenced or not; or re-deriving the subject
from that raw body (no stripping at all) disagrees with the subject the stripped path produced —
including one reading having a subject the other does not. Either condition is itself the
ambiguity a stripper failing to hide something would create, so neither reading is trusted over
the other. A third condition (round 7.3, sec-1688-A1) covers a hiding construct both readings
see the same way: the raw body contains, anywhere, the opener of one of the three raw-HTML
block kinds a renderer drops whole — a processing instruction (`<?`), a declaration (`<!`
followed by an ASCII letter), or a CDATA section (`<![CDATA[`). A filing has no use for any of
them, and a whole fork-test block wrapped in one would be invisible in the issue. This never
touches the block's other required fields (`option:`/`default:`/
`caught-by:`/`ruled-check:`) — only the subject — so a filing this catches still lands on
`needs-decision` rather than being refused outright. Beyond those three openers the backstop
catches DISAGREEMENT only: any other line that both readings see the same way but a renderer
or sanitizer hides (a raw HTML element, for example) is not caught by it.

**Known limit.** A key-shaped `subject:` line placed directly under the block's last line,
with no blank line between, is part of the contiguous run (rule 3), so it is read as the
block's subject. That line is visible in the rendered block and cannot be told apart from the
documented subject-last form, and the gate reads the body once, at filing time, so a later edit
to the issue does not change the outcome. It is stated here as a limit of the grammar, not
claimed fixed.

An `option:` line with an empty `works-because` or `consequence` is not COUNTED — an option
the filer believes cannot work is not written as an option; it belongs in the prose as a
rejected alternative. Each option needs its own letter: two `option:` lines with the same
letter (case-insensitive on the LETTER; the `option:` key itself must be exactly lowercase, per
the grammar above) are refused, since one option written twice is still one option.
`default:` names a counted option by its bare letter, optionally followed by ` — <text>`; a
value that does not open with a letter is reported as malformed, not as missing. `caught-by`
is the human-held gate that would catch a wrong guess on the default (a draft PR awaiting
merge, a flip CI still runs, an issue close still to happen, or `nothing`, meaning no gate
catches it) — the KEY is case-bound, but its enum VALUE (`draft-pr`/`flip`/`issue-close`/
`nothing`) still reads case-insensitively. `ruled-check` records the search for an existing
ruling on the same question — the item's own thread and the tracker for the item id — so a
filer cannot skip checking whether it was already decided. Name the search by its SUBJECT, e.g.
`ruled-check: searched this item's thread and the tracker for "sla-days help text" → nothing on record`;
that line reads clean. The line is read for one-way terms (below), so a line naming a
driver-owned act — "searched closed needs-decision issues → nothing" matches the auto-close
pattern — keeps the item on `needs-decision`: the safe direction, but a needless one. The arrow accepts `→` or `->`, and the dash before "what it
is" accepts an em dash, en dash, or a plain hyphen. `subject:` is OPTIONAL and never checked
for structural well-formedness — a missing or ambiguous one is never refused — but it is the
ONLY line the notice lane's positive reversible-signal test reads (below), and only when the
BOUNDED, CONTIGUOUS block (rule 3 above) carries EXACTLY ONE `subject:` line: a filing with no
`subject:` line, or more than one, simply never admits (the same fail-closed default either
way).

**Outcomes, in this precedence:**

1. **No block, an unparseable block, a missing or malformed line, a duplicate option letter,
   or a `default` naming no counted option** → **exit 5**, naming every problem found.
   `--force-new --reason` is the only bypass, as for every refusal in this tool; it files
   the item under `needs-decision`.
2. **Fewer than two counted options** → **exit 5**. For an item that is NOT one-way (below),
   the refusal names the three `--no-fork` re-routes: a genuinely single-option question is a
   work item, never a decision. For a ONE-WAY item the refusal names no re-route — every
   `--no-fork` value files off the driver's queue — and offers only `--force-new --reason`,
   which files it under `needs-decision`.
3. **Two or more counted options and `caught-by: nothing`** → filed under `needs-decision`.
4. **Two or more counted options, a `caught-by` gate, and the notice-lane test passes** →
   the **notice lane**: the issue is labelled `desk-decided` and a `## Desk-decided` block is
   appended — the fixed heading, the SAME `<!-- desk-r3-decision v1 -->` marker
   `deskdigest`'s R-3 veto surface already reads (see "Classification (R-3)" above), then
   `decision:` (the default's text), `alternative:` (the other counted options) and `cost:`
   (the `caught-by` gate). The filer proceeds on the default; the item never parks.
   Otherwise → filed under `needs-decision`.

**The notice-lane test fails CLOSED** (`internal/deskkit/noticelane.go`,
`deskkit.NoticeLaneVerdict`). An item is admitted only when ALL of these hold:

- no caller label marks it one-way: `human-only`, `security`, `gate:human`;
- it is not a human-only hand-off: `deskfile` checks this before the verdict, with the same
  test its act gate uses, so a body whose first non-blank line opens with `BLOCKED-ON-HUMAN`
  stays on `needs-decision` just as the `human-only` label does, and `--no-fork` refuses it;
- no one-way term appears in the title or body — neither a `deskkit.HumanOnlySignals` needle
  (the list `deskdigest`'s classifier uses) nor a `deskkit.OneWayPatterns` match. The
  patterns are word-bounded and cover: merge; ready-flip; push to main and force-push;
  tag/release/ship and version numbers; disabling, weakening, bypassing or loosening a
  control, branch protection, rulesets, the leak sweep, guardrails; keys, signing, custody,
  PII, passwords, certificates, rotation, encryption; money, funds, payment, vaults,
  settlement, pricing, fees, refunds; identity, auth, login/sign-in, SSO/OAuth/OIDC/SAML,
  realms, impersonation; delete, overwrite, wipe, purge, truncate, destroy, erase, drop of
  durable data; public, publish, external, vendors, third parties, send, email, announce,
  customers, partners, upload, export; infrastructure, deploy, prod, live, clusters, DNS,
  databases, migrations, servers, runners; GitHub App permissions, `actions: write`,
  read/write/admin access, grants, installations, admin, privilege, approval, self-review,
  sign-off, ratification, veto, CODEOWNERS; `gate:human` / `human gate` / `human-only` in
  any spelling; a commit or write straight/directly to main and anything "without a PR" or
  "without review"; taking a PR out of draft or from draft to ready; required reviewers and
  dismissing reviews; 2FA/MFA/two-factor; `--no-verify`, hooks, unsigned commits and
  signatures; the trust gate, trusted lists, the roster, "anyone" and "any commenter"; owners,
  roles, maintainers, members; archiving, transferring, visibility, private, moving to
  another org, renaming a repo or org; auto-closing, or closing `needs-decision` /
  `human-only` items; charges, cards, credit, purchases, subscriptions, billing; and a
  control-verb class — turn off, switch off, stop requiring, no longer require, skip, opt
  out, remove, relax, waive, suppress, silence, "allow … without", drop … requirement —
  within a few words of a control noun (check, scan, gate, guard, hook, review, requirement,
  protection, lint, test, CI, verification, assertion, signing, policy, rule, control, alert),
  in either order;
- a POSITIVE, CONTENT-BEARING R-3 reversible signal is present in the fork-test block's
  DECLARED SUBJECT — the `subject:` line, and nothing else (`deskkit.FirstNoticeLaneSignal`:
  docs wording, typo, phrasing, a table column). The SHAPE-only needles in
  `deskkit.ReversibleSignals` (`deskkit.NoticeLaneShapeOnlyNeedles`) never admit on their own,
  for two different reasons:
  - `tool default`, `default value`, `flag default`, `rename the` name the SHAPE of a change
    and nothing about what it governs ("tool default: build untrusted fork heads in CI"), so
    as an admission signal they admitted every one-way act the keyword list had not named
    (round 3).
  - `lint level`, `lint severity`, `notice or error`, `port-or-drop`/`port or drop` are, BY
    CONSTRUCTION, always a classification question about SOME check or job, named in the
    subject or not — a lint level is the level of some check — so an admission rule keyed on
    a check/job NOUN (below) only ever caught the phrasings it enumerated, never a check
    named by its own name ("lint level for pin-consistency: notice or error?" admitted until
    round 5, since `pin-consistency` names no noun the noun scan recognises).

  A match on any of these nine is a VETO, checked BEFORE the content-needle scan: an item
  whose subject pairs a shape-only phrase with an unrelated, otherwise-admitting needle
  ("wording of the pin-consistency lint level: notice or error" — "wording" is a real
  `ReversibleSignals` needle) still stays on `needs-decision` (round 6) — the shape-only phrase
  is never outvoted by a second needle in the same subject. An item whose only reversible
  signal is one of these nine, paired or not, stays on `needs-decision`.
  `deskdigest`'s display classifier still reads every one of them (from title+body, unchanged
  — the subject-only read below, and the shape-only exclusion, are deskfile's admission gate
  ONLY: the classifier's "reversible" display class and deskfile's notice-lane admission can
  disagree on the same item).

  **Every needle match — shape-only veto and content-bearing alike — collapses separators
  first** (`deskkit.collapseSeparators`, round 7.1, security review sec-1688-S1 advisory): a
  run of whitespace, underscore, dot, slash or hyphen in either the subject or the needle
  becomes a single space before comparing, so `lint_level`, `lint-level`, `lint.level` and a
  doubled space all compare equal to the needle `lint level` as written. Before this, a
  different separator spelling had to be enumerated as its own needle (`port-or-drop` next to
  `port or drop`) and still missed whatever spelling was not enumerated. The CI check/job
  backstop (`ciCheckOrJobRe`) reads the collapsed subject too, not only the raw one
  (`deskkit.namesCICheckOrJob`, round 7.2), so `leak_sweep`, `leak.sweep` and `ci_checks` are
  caught alongside `leak-sweep`. The veto also matches each shape-only needle's plural
  (`lint levels`, `tool defaults`; `deskkit.subjectContainsVetoNeedle`, round 7.2) — the `-s`
  and `-es` forms, and for a needle ending in `y` the `-ies` form (`lint severities`, round
  7.3) — so a plural spelling cannot slip past it to a paired content needle.

  **Any non-ASCII character anywhere in the subject fails closed, before any needle or
  `ciCheckOrJobRe` check runs** (`deskkit.hasNonASCIIByte`, round 7.1, security review
  sec-1688-S1 advisory). `normalizeHyphens` (round 6/7) widens to a fixed list of Unicode
  hyphen/dash look-alikes, but a fixed list is inherently finite — a look-alike outside it, a
  non-breaking space, or a zero-width character, still slips past a check-name or needle scan
  built on ASCII literals. Refusing the whole class at once, rather than enumerating further
  code points, is the fail-closed direction this file's own design already takes everywhere
  else.

  **The reversible signal is read from `subject:` alone, never the title or body prose**
  (`deskkit.NoticeLaneVerdict`, security review sec-1688-S1, round 4). A title routinely
  carries more than one clause — "Tool default: let the desk commit to main when CI is green?
  Fix the help-text wording too." is a one-way governance question PLUS an incidental
  "wording" fix tacked on — and a scan of the whole string admits on whichever clause happens
  to carry a reversible needle, not on what the filing is actually about. The filer states, in
  `subject:`, what is actually being decided; only that line is read for the reversible
  signal, and only when the fork-test section carries EXACTLY ONE `subject:` line and it is
  not `>`-quoted (round 5, below). No usable `subject:` line at all means no reversible
  signal, ever — the same fail-closed default as an item on neither list.

  A subject that names a real CI check or job by a GENERIC noun is refused independently of
  the shape-only exclusion above: `deskkit.ciCheckOrJobRe` matches the
  "check"/"job"/"workflow"/"pipeline" nouns, and this codebase's own `<word>-sweep` /
  `<word> check` compounds — leak-sweep, control-sweep, pattern-sweep, "the leak check" — and
  refuses admission on ANY reversible needle when the subject names one of these, not only the
  four shape-only needles ("lint level for the control-sweep check: notice or error?",
  "port-or-drop the pattern-sweep job?"). It is a backstop now, not the only guard on the
  round-4 shape: a longer noun list here was tried and kept missing checks named by their own
  name rather than a generic noun (pin-consistency, skillslint, forge-surface, build-test,
  govulncheck, CodeQL — security review sec-1688-S1, round 5), which is why the four
  lint-level/port-or-drop needles moved to the unconditional shape-only exclusion above
  instead of growing this noun list further. `forkgate_round4_test.go` pins the round-4
  mechanisms against the arbiter packet's twelve probes plus its control case
  (issuecomment-5840449031); `forkgate_round5_test.go` pins the round-5 fix against the
  security re-review's clause-1/clause-2 probes and the named-check subjects
  (medici-finance/assay#1688).

  **The declared subject itself must be unambiguous** (`parseForkTest`, security review
  sec-1688-S1). Rounds 5-6 found that prose after the block with no heading in between was
  still read as part of the section — including a `>`-quoted line, and a plain trailing line
  separated only by a blank line — and that when two or more `subject:` lines appeared, the
  parser used to keep only the LAST one, so an honest first subject could be silently
  overridden by an incidental second line or a leftover template placeholder. Round 7's strict
  grammar (above) closes the whole class at once: the section is the bounded, contiguous run of
  key lines, so nothing past a blank line, a fence, a heading, or any other non-key line is ever
  part of it regardless of what it looks like, and a `>`-quoted or bulleted line was never a key
  line to begin with. `parseForkTest` reads a declared subject only when that bounded run has
  exactly one `subject:` line; zero or more than one leaves no declared subject, the same
  fail-closed default either way.

An item that matches neither list stays on `needs-decision`: the absence of a one-way term is
not evidence that an item is reversible, and a reversible signal never outranks a one-way
term: "the docs wording for the trust gate" is one-way, because what the wording is about is
a control. The one-way check reads the whole title and body, the `ruled-check:` and `subject:` lines
included — `ruled-check:` is where a filer names the subject of the SEARCH (not to be
confused with the block's own `subject:` line, which names the subject of the DECISION). The
one exemption is
the `ruling` needle on that line alone, whose wording is the grammar's own record of a search
for a prior ruling (it would otherwise trip on every filing); every other needle and pattern
still reads it (`deskkit.OneWayExempting`). The reversible signal is never read from the
`ruled-check:` line, so that line can keep a filing on the queue but never admit it. The list is
deliberately broad: a false one-way costs one item staying on the driver's queue; a miss
costs a decision taken without them. A keyword list is still only a keyword list — review
of the filing remains the layer above it, and the notice lane's own record (the digest's
seven-day veto window) is the layer after it.

**`--no-fork <brief-contradicts-artifact | wrong-repo | tool-false-positive>`** re-routes the
fewer-than-two-options refusal by filing the item WITHOUT the `needs-decision` label:

| value | title prefix | addressed | body must carry |
|---|---|---|---|
| `brief-contradicts-artifact` | `amend brief:` | `--to desk` (the coordinator's authoring work) | the brief id it amends and, backtick-quoted, the artifact it contradicts |
| `wrong-repo` | `re-dispatch:` | `--to worker` (`--to` shares `--raised-by`'s roster vocabulary — the skill's own name `worker-desk` is never a valid role here) | an `owner/repo` token naming where the work belongs |
| `tool-false-positive` | — | — (label `bug`) | the tool's refusal text in a fenced block |

`--no-fork` refuses a one-way item (the same check as the notice lane's first two bullets):
it is a route off the driver's queue, and a one-way item never takes one. `--no-fork` and
`--label needs-decision` are mutually exclusive. The title prefix and addressee for the first
two values are composed by the tool, not trusted to free text; the content requirement for
each is checked against its shape (a repo token, a brief-id-shaped token plus a quoted path,
a fenced block) rather than parsed for meaning — review still judges whether the content
actually says what the shape requires.

**Label writes are add-first.** The issue is created, then ONE label write applies the
caller's labels — `needs-decision` included — plus, on the notice lane, `desk-decided`; only
after that write lands does a SECOND write take `needs-decision` off. A failure of the second
write exits 6 with the issue carrying both labels, so it is still on the driver's queue (and
`deskdigest` keeps it as a Queue row). A failure of the FIRST write exits 6 with the issue
carrying no labels — the same unlabelled state any `deskfile new` filing is left in when its
label write fails — and the exit code is the signal to re-label it by hand.
`desk-decided` is created on first use through `deskkit`'s `LabelChange` ensure-exists path
(the one `deskflip` and `deskpost`'s mechanical labels use), with the one colour and
description `deskkit` declares for it (`deskpr --decided` creates it with the same spec on a
PR). It is never a caller `--label`: `deskfile new --label desk-decided` is refused (exit 5),
`--force-new` included, and so is a caller body that already carries the
`<!-- desk-r3-decision v1 -->` marker in ANY spelling — any case, any whitespace inside the
comment, any version (`deskkit.HasDeskDecidedMarkerClaim`, a strict superset of
`deskkit.DeskDecidedMarkerRe`, the one pattern `deskdigest` reads the marker with). The marker
in an issue body is the notice lane's record that the gate admitted the filing, and only the
tool writes it.

**Audit.** Every `new` filing that reaches the gate records its route on the local audit
line: `lane=desk-decided (<the reversible signal>)`, `lane=needs-decision (<why it stayed>)`,
or `no-fork=<value>`.

**In the digest.** `deskdigest` collects `desk-decided` alongside `needs-decision` and
`human-only`, lists each notice once — in the desk-decisions section, with its veto date —
and does not list that notice as a Queue row. The Queue skips a `desk-decided` item ONLY when
the desk-decisions section actually lists it (a trusted author's marker): a `desk-decided`
label with no marker, or with a marker from an author off the roster, keeps its Queue row
rather than vanishing from both sections. An item that carries `desk-decided` AND still
carries `needs-decision` or `human-only` keeps its Queue row too. The classifier strips the
tool-written `## Desk-decided` block before matching, so a notice is never classified on the
tool's own field names.

## deskclose — the issue-CLOSING gate (issue-flow brief 03)

`cmd/deskclose` is the counterpart to `deskfile`. Filing is cheap and closing was
impossible, so the backlog only grew: the only sanctioned exit was a full fix-PR cycle and
the reject/duplicate exit sat at 2-4% of closes. `deskclose` makes a small number of narrow
close lanes executable — and makes every other close impossible rather than merely
forbidden.

```bash
deskclose duplicate      -R <owner/repo> <item> --of <ref> --mined <summary> [--kind K] [--of-kind K]
deskclose superseded     -R <owner/repo> <item> --by <ref> [--kind K] [--by-kind K] [--dispute <reason>]
deskclose review-request -R <owner/repo> <item> [--kind K]
deskclose manifest       -R <owner/repo> --file <manifest.yaml> [--resume-from <N>] [--max-wait <dur>]
deskclose self-withdraw  -R <owner/repo> <item> --because {superseded|abandoned} [--by <ref>] [--kind K]
deskclose verify-gate-refire -R <owner/repo> <item> --reason <text> [--kind K]
```

### Typed item references

`<item>` and every `<ref>` take a number that may STATE which kind of object it names:

| Form | Means |
|---|---|
| `N` · `#N` · `owner/repo#N` | kind unstated — the forge resolves it |
| `!N` · `owner/repo!N` | a merge request / pull request |
| the object's web URL | the kind the URL's own path states (`…/issues/N`, `…/pull/N`, `…/-/merge_requests/N`) |

`#N` is **neutral, not "an issue"**: on a forge with ONE number sequence it is the ordinary
way to write a pull-request reference, and it keeps that meaning here. Where a project
numbers issues and merge requests **separately**, one number can name two different objects,
and reading it would be a guess — so a bare number stays a could-not-check refusal there, and
the kind is stated instead: `!N`, or the kind flag (`--kind` for `<item>`; `--of-kind` /
`--by-kind` for that mode's target; `K` is `issue` or `mr`, with `pr` an alias of `mr`). A
sigil and a kind flag that disagree are refused, never resolved in favour of one of them.

The stated kind selects the endpoint for every read and write the lane makes — the item read,
the comment, the proposal-thread read and the close. Without it the close addresses the issue
sequence, so on a project carrying both kinds at one number it closes the object the caller
never named.

### The superseded lane is two-role, keyed on the token

`deskclose superseded` takes its role from the session App and the roster's
`worker=` and `reviewer=` bindings. **No flag selects the role.** The last visible
proposal from the configured worker login and numeric account ID stands. A missing
worker ID pin stops the lane with exit 6 before a proposal or verdict is written.

| Token role | What the verb does | Writes | Closes? |
|---|---|---|---|
| worker | **proposes** — requires the PR's disposition record naming `--by`, and a target that exists and is not closed-unmerged | `superseded?` label + a `<!-- desk-superseded-proposal v1 -->` marker comment | never; `--dispute` is refused |
| reviewer | **confirms** — requires a standing proposal by a *different* actor naming the *same* target, the target genuinely MERGED, and the R-1 ruling gate | verdict comment (`SUPERSEDED-CONFIRMED`, marker block) on the item, a back-reference on the target, then the close | yes |
| reviewer, `--dispute <why>` | **disputes** — same standing-proposal rule | `SUPERSEDED-DISPUTED: <why>` comment, then the `needs-decision` label | never — and every later close is refused by the decision-label gate |
| anything else | refused (5); an unreadable identity is could-not-check (6); a roster binding both roles to one App is refused | none | — |

The same-actor check rests on the comment's **forge-attested author**, never on the
self-reported `Proposed-By:` line. The **manifest** lane is deliberately not role-keyed: a
manifest row is authorized by a human whose comment carries the row set's digest, which is
a stronger authority than a reviewer's confirmation. The design note (`superseded-confirmation.md`
in the desk-tools planning stream) carries the flow, the pros/cons and the brief-level semantics;
the mutation sweep is `cmd/deskclose/mutations.json`.

### The human-decided triage close writes a decision record

`deskclose triage --disposition human-decided --decision <ruling permalink> --tracker <ref>`
closes a ruled decision issue. For an issue still labelled `needs-decision`, give it the
original, unedited human reply and a separate tracker. On a generated decision, the reply
names the board ID and one offered option, such as `sample/02: 1`. A later human reply,
a new question, or a reopened decision requires fresh evidence. The command confirms
`human-decided` before removing `needs-decision`, then posts the ruling and closes the
issue. A failed label change leaves the issue open and can be retried. Use `--dry-run`
to preview the labels and closing comment.

It authorizes only on the ruling comment on that issue, after
verifying that its author is the blessing authority. The permalink is the forge's own link to
that one comment: `https://github.com/<owner>/<repo>/issues/<N>#issuecomment-<id>` on GitHub,
`https://<host>/<group>/<project>/-/issues/<N>#note_<id>` on GitLab. Its forge, host and
project must be the ones serving the issue, and its number must be the issue's; anything else
is refused before any read, as is a thread link with no comment anchor. The comment is then
fetched from the forge, and a fetch that fails refuses (exit 6). On GitLab the author check
compares the note author's username and numeric user id with the roster's `ASSAY_BLESS_LOGIN`
pin, so a GitLab project's roster pins the GitLab account. It also writes one
`human-decision-v1` record. The record holds:

- the offered option ids, each with the sha256 of the option's text;
- the recommended id;
- the picked id, or `ambiguous` / `unparsed`;
- `ruler: driver`;
- the issue-opened, ask, ruling and recording times, with the two latencies in seconds;
- `edit_state`: whether the body, a relay it read or the ruling was edited after the ruling
  (`edited` records no pick and no recommendation; `unverifiable` when the forge did not say).

It never holds option or ruling text, and never a login or account id the tool reads. Its one
free-form field, `brief`, is copied from the issue body's marker and held to the
`<stream>/<NN>` grammar, which bounds its shape, not its meaning. A ruling a person could read as
anything other than one option is `unparsed`. The record is written twice, as the same JSON
bytes:

| Copy | Where | When |
|---|---|---|
| forge | a `<!-- human-decision-v1 {…} -->` block appended to the close comment | rides the comment write, before the close |
| local | one line of `~/.config/assay/decision-records.jsonl` (0600, append-only, never through a symlink) | after the close is confirmed |

The record never stops the close:

- An invalid record is not written. The audit line says `decision-record: invalid (<field>)`.
- If the outbound check refuses the comment with the block, the comment is posted without it
  and the local line is the only copy. The audit line says `decision-record: local only (…)`.
- A thread that cannot be re-read writes no record. The audit line says
  `decision-record: unrecorded (…)`.
- A failed local append leaves the forge copy standing. The audit line and stderr say
  `decision-record: local-unwritten`.
- `--dry-run` prints the block and writes nothing.

A comment write that fails for any other reason fails the close as it would with no record;
it is attempted once and never retried without the block.
A re-run after a failed close writes a second record for the same ruling. The record's
guards are pinned by `go run ./cmd/muhar -spec cmd/deskclose/decisionrecord-mutations.json`.

The not-planned triage lane and every other lane write no record.

The Options parse is `deskkit.ParseDecisionOptions`, shared with `deskinbox`. The schema,
the pick rules (anchor, lettering, `ambiguous`), the visibility and authenticity rules, and
the never-recorded list are in the `human-decision-v1` schema doc, which lives in the planning
stream that specified the record.

### Two identity+structure lanes — no artifact cited, because nothing of anyone else's is closed

Every ruled lane above authorizes on a FETCHED HUMAN ARTIFACT because it closes OTHER
people's items. Two lanes close nothing that belongs to another party, so neither consults the
R-1 ruling gate (`gateFor` is never called — a test runs each with R-1 unsigned and the rulings
file absent and asserts the grant cache is still nil) and neither is a manifest row mode.
Neither adds a `--force`, a `--yes` or an environment override; the same source scan covers
them.

| Lane | Who | Acts on | The single control | Its independent second layer |
|---|---|---|---|---|
| `self-withdraw` | the **authoring App**'s own session (the DESK_LOOP-selected role) | its OWN open **draft** change | the **authorship pin** — `SameActor(pr.Author.Login, RoleAppLogin(role))` AND `pr.Author.ID == RoleBotIdentity(role).ID`, id nonzero. Login alone is the same-named-account spoof the id refuses; an unpinned roster id is could-not-check, never a login-only pass | the installation token's own write scope (a repo the App is not installed on 404s before the pin matters), and the unchanged decision-label absolute refusal |
| `verify-gate-refire` | the **verifier** session only (`verify-desk` loop → `verifier` role) | a **closed issue** carrying `verify-gate` | the **role+label pin** — any other resolved role (worker, reviewer, desk) is refused by name; no `verify-gate` label is refused naming it; a change is refused; an already-open card is a no-op | **not in this codebase**: the repository's `verify-gate-close.yml` reopens ANY close of a `verify-gate` issue whose sender is not an allowlisted human, on a signal (`sender.type`) the forge reports for the token that made the call — so a bot's close can never complete the human sign-off, whatever this lane decides |

**`self-withdraw`** reads the change once (`GetPullRequest`: draft flag, author, labels), then in
order: already closed → no-op; decision label → refused (before any lane check); not a draft →
refused ("a PR out for review is not this lane's business"); authorship pin, each half refusing
by name; comment, then close. `--because superseded` requires `--by <ref>` (recorded in the
comment, **not verified merged** — the author's own statement about its own item, as a human
closing their own PR needs no second party to confirm the reason); `--because abandoned`
refuses a `--by`. No disposition record is consulted: the finding-then-execution split is for
lanes that act on someone else's work. `--kind issue` is refused pre-flight — the item is a
change by construction, so on a two-sequence forge write `!N` (or nothing).

**`verify-gate-refire`** exists for a verifier re-running a `verify-gate` cycle: the card's
close event has to fire again. In order: role gate; read; a pull request → refused; already open
→ no-op (a retried cycle must not fail on the second call); decision label → refused; no
`verify-gate` label → refused; then **reopen → comment → close**, three charged writes on the
one item, the comment stating `--reason` (mandatory) under both the reopen and the re-close
line and stating explicitly that this is **not the human sign-off**. The close carries no state
reason. `--kind mr` is refused pre-flight — a card is an issue. This is the only reopen in the
package: `reopenItem` has one caller, is always followed by a close in the same invocation, and
is scoped to a surface the desk cannot unilaterally complete a sign-off on regardless.

### `manifest` is the documented human-ruled BATCH lane

Many items, one recorded ruling, one digest-bound authorization. The generic shape: a human
ruling retires N stale-or-duplicate items in one sitting (a naming migration is superseded by
its final PR; a batch of watch-and-reject entries expires together). The human states the
ruling **once, in a single forge comment**, and that SAME comment becomes the manifest's
`authorized-by:` — its permalink names the ruling, and `deskclose manifest`'s own digest check
(`Digest()` over issue/mode/target/mined per row) binds it to exactly the row set the human
saw. There is no second "ruling URL" field to add: the authorizing comment already IS the
ruling's own artifact when the human writes it as one, and `authorizeManifest` already refuses
a batch whose digest does not match what that comment carries — a row added, retargeted or
re-moded after the human looked invalidates the authorization outright. Nothing about this
lane changed; this paragraph is the sanctioned shape written down.

### The authorization gate is the whole tool

`deskclose` closes other people's work in bulk. The single property that makes that safe is
that every closure traces to a human-authored artifact that the tool **fetched and
verified** — never to a flag the caller set, a login the caller claimed, or a file the
caller wrote. Two gates, both fail-closed, both before any write:

1. **The ruling gate** (every mode). `R-1` in the issue-flow ruling register must
   carry a `Sign-off` URL, and that URL must resolve to a comment authored by the
   **configured blessing authority** (`deskkit.IsBlessAuthorityIDStrict` — one human login,
   pinned to a numeric user id). The file states the CLAIM; the fetch is what makes it
   authority, so editing the register in your own worktree only changes which URL gets
   fetched. **R-1 is unsigned today, so `deskclose` currently closes nothing in any mode.**
2. **The manifest gate** (manifest mode). The manifest names its own authorizing comment,
   and that comment's body must carry the manifest's content **digest**. Authorization
   therefore binds to an exact row set: an approval cannot be replayed onto a different
   manifest, and a row added, retargeted or re-moded after the human looked invalidates it.

Why login alone cannot gate this: the desk, the workers and the human reach GitHub through
overlapping identities, and a shared automation account reports `"type": "User"` exactly as
a person does. Type-checking is necessary and not sufficient — the author must be the
roster's single pinned blessing authority. `deskkit.TrustedAuthor` is deliberately NOT used
here: it is a much wider set containing every desk App, and using it would let the desk
authorize its own batch.

**There is no `--force`, no `--yes`, and no environment override.** A test parses the
package sources and fails on any of them, or on any `os.Getenv` call. The escape hatch for
"the human has not authorized this batch" is the human authorizing the batch.

### The refusal matrix

| Refusal | Exit | Why |
|---|---|---|
| unknown mode | 5 | the mode set is closed; the dispatcher's default arm is the enumeration |
| `needs-decision` / `human-decided` label | 5 | decision items exit via the decision digest (brief 06) where a human reads them one at a time — never a sweep; absolute, including manifest rows |
| referenced PR closed-unmerged | 5 | read from the **pulls** endpoint's `merged`, not the issues endpoint's `state`; work that did not land cannot supersede a live issue |
| review-request body naming 0 or ≥2 PRs | 5 | a guess here closes the wrong item |
| authorization by an App / a shared automation account / the right login with a wrong id | 5 | see above |
| the manifest's digest absent from the authorizing comment | 5 | the approval is for some other row set |
| unknown manifest key, mode, or missing `target`/`mined` | 5 | a dropped line is a row the human approved and the tool did something else with |
| repo (or a cross-repo target) outside `deskkit.IsAllowedRepo` | 5 | no second repo list, no widening flag |
| PR target recorded `NEEDS-REBASE` | 5 | the disposition record says live work |
| PR target with no disposition record | 5 | `deskclose` executes a finding; it does not make one |
| `self-withdraw` on a non-draft, another author's change, a login match with the wrong bot id, or a `needs-decision` draft | 5 | the lane is the App's own unreviewed proposal and nothing wider; login AND id, never login alone |
| `self-withdraw` with an unpinned roster bot id, or an item that is not a pull request | 6 | could-not-check is never a login-only pass |
| `verify-gate-refire` under a worker / reviewer / any non-verifier role, on an item without `verify-gate`, or on a pull request | 5 | role+label pin; not a general reopen tool |
| record Evidence naming a different target than the caller | 5 | the tool does not pick a winner between them |
| rulings file / label set / PR state / authorization / record **unreadable** | 6 | could-not-check is never authorization, and never "clean" |
| write budget spent | 4 | wait-and-resume — see below |

Every refusal above ships with a positive control in `deskclose_test.go`: the same scenario
with the one refused property fixed, asserted to reach exit 0 and perform its two writes. A
check never observed to both pass and fail is a comment that happens to compile.

### Batch discipline

A manifest applies **one row at a time**, each with its own audit line, and each row is a
comment **then** a close — two charged writes, in that order, so the trail naming the lane,
the canonical target and the authorizing artifact survives even a batch that turns out to be
wrong. Reopen is cheap; an unexplained close is not. A close whose post-close re-read still
shows the item open adds one more charged write — a repair issue on the item's repo, deduped
by exact title and recorded as its own audit line — and fails the row (exit 6), which stops
the batch.

- **A hard error stops the run**, leaving every later row untouched, and prints the exact
  `--resume-from <N>` to continue with.
- **A rate-limit refusal is not an error.** Exit 4 makes the loop sleep for the stated
  retry-after and retry the **same row**. It never advances the cursor and never skips: a
  batch closer that silently skips is worse than one that stops, because the operator
  believes the batch is done. If the accumulated wait would exceed `--max-wait` the run
  exits cleanly on exit 4, still naming the unapplied row.
- **Already-closed rows are idempotent no-ops**, so a resumed run is always safe.

### Composition with the disposition record

A pull-request target must already carry a machine-readable disposition
record (the `disposition:<verdict>` label plus the `<!-- desk-disposition v1 -->` marker
comment). `deskclose` **reads** that record by shelling out to `deskdisposition read
--json`; it does not re-derive the verdict and does not parse the marker itself. Two copies
of that parser would be two things to drift, and the drift would be silent in the dangerous
direction — a marker `deskclose` failed to recognise reads as "no record", which on the
write side means "close it anyway". A `deskdisposition` that is absent or errors is
`could-not-check` (exit 6), never "no record found".

The split is deliberate and is stated on both sides: the record captures the **finding**
(a worker's terminal verdict, with evidence); `deskclose` supplies the **authorization** and
the execution. Neither half can close an item on its own.

## deskdigest — one batched weekly decision queue (issue-flow brief 06)

`cmd/deskdigest` turns N decision interrupts into one sitting. Measured live on 2026-08-13
across the two tracked repos, **21 open `needs-decision` issues** were queued on one person,
the oldest open since 2026-07-15 — 29 days. Each reached him as its own issue hoping to be
noticed, and several parked real work behind them. The digest batches them into one weekly
issue: repo#N, age, the question, an R-3 classification with its reason, the desk's
recommendation, and a default-if-no-answer.

```bash
deskdigest --repos <a,b> [--dry-run]                       # print the digest, write nothing
deskdigest --all-repos --post --digest-repo <owner/repo>   # create-or-update this week's issue
           [--rulings <path>] [--now <RFC3339>] [--week 2026-W33]
```

Choose repositories from the roster’s `ASSAY_SCAN_REPOS` with `--repos <owner/repo,…>`,
or use `--all-repos` for the whole list. Each supplied name must match a scan entry exactly.
A bare run or a list containing an unlisted repository stops before any forge read.

### Three invariants, and they are why it exists

1. **An empty week is a REPORT, not a skip.** A digest that omits a week with nothing in it
   is byte-identical, from the reader's side, to a digest whose generator crashed, whose
   credential expired, or whose schedule was deleted. So the zero case says the most: it
   states `0 items`, names every repo it read, and says how the reader tells this apart from
   silence. `--post` publishes it.
2. **No safe default.** An item the engine cannot place renders `unclassified` — needs a look
   — and never silently as `reversible`. The desk-decides lane is entered only by a POSITIVE
   signal; nothing arrives there by exhausting the alternatives. The suite carries a
   positive control (`TestNoDefaultControlCanFail`) that runs the same predicate against a
   defaulting classifier and asserts it is caught.
3. **Could-not-read is its own state**, at three granularities: an item whose comment thread
   did not come back, a repo that did not answer, and a label that does not EXIST yet.
   That last one is not hypothetical — `gh issue list --label human-only` returns `[]` and
   exit 0 in a repo where the label has never been created, so without the label-inventory
   probe the digest would report an empty human-only queue every week for a label nobody
   has applied. `human-only` is in exactly that state in both tracked repos today.

### A note on the two names

The brief spells the classes `reversible | <the human>-only` and names the infra label after
the one human. Both ship here as **`human-only`**, because this tree's publication boundary
refuses a personal name or handle in source that stages for publication: `leaksweep`'s
`tree-sweep` fails the branch on either token, and "genericise to `human:<name>`" is the
standing instruction it prints. The substance is unchanged — `human-only` IS the brief's
lane, and the `human-only` label IS the brief's infra-asks label. Consequence for the next
brief in the stream: **a later sweep must apply `human-only`**, or the digest will
keep reporting a label nobody created.

### Classification (R-3), highest precedence first

| # | Input | Effect |
|---|---|---|
| 1 | a comment by the roster's blessing authority carrying `decision-class: …` | always wins; latest comment operative |
| 2 | the `human-only` label | human-only — an infra ask only the human can perform |
| 3 | `decision-class: …` in the issue body, **trusted author only** | override |
| 4 | R-3's own criteria | any irreversible/mechanism/security/spend signal → human-only; a one-commit-reversal signal and no human-only signal → reversible |
| 5 | nothing fired | **unclassified** |

Two of those rows carry a security property rather than a convenience. The blessing-authority
check is the strict id-pinned form (`IsBlessAuthorityIDStrict` plus `type == "User"`), because
a login is a claim about a name and shared automation accounts report `type: User` exactly as
a person does. And the body override is honoured **only for a trusted author**: the body of an
issue is written by whoever opened it, so obeying an untrusted one would let an outside author
move their own item into the lane the desk decides without asking. That is not an override, it
is a self-service authority grant; it is refused, and the item lands on `unclassified`.

The tie-break inside row 4 is deliberate: an item that is both a docs-wording change and a
security change is a security change. A false human-only costs one item staying in the human's
queue that could have left it. A false reversible costs a decision taken without them.

### R-3's standing, and what the digest says about it

`deskdigest` reports `R-3`'s sign-off standing from the issue-flow ruling register in the
digest's first section. It does not parse the register itself: it delegates to
`deskkit.ReadSignOff`, the house's ONE reader for "has a human signed this ruling?", and maps
that reader's three states onto its own trio. A rulings register records process authority no
agent holds, so every gate that consumes one must parse it the same way — a second parser is a
second answer, and the two drift silently. `deskclose` reads the same file through the same
function to ACT (it fetches the artifact and verifies its author before closing anything);
`deskdigest` reads it through the same function to REPORT (it prints the claim and never
fetches). Two verify steps on one parse, not two parsers.

Where the register carries no sign-off, the desk holds no delegated decision authority, the
reversible column is a **proposal for what could be delegated** rather than a claim that it has
been, and a reversible row renders `no default — R-3 unsigned, so the desk cannot decide it
either`. Where the register **records** a sign-off artifact — R-3 has carried one since
2026-08-13 (`pull/931`) — the digest reports the URL as a **claim** and a reversible row renders
`desk may decide under R-3; 7-day veto once recorded here`. Reporting the claim does not enact
anything: the digest still only prints a table, and the veto surface is the digest itself.
`deskdigest` labels the URL a claim and never verifies it — the tool that acts on R-3
(`deskclose`) is the one that fetches and verifies the artifact's author, because reporting
"R-3 is signed" on the strength of a file any caller can edit would put a false authority
statement in front of the one person the digest exists to inform.

Because the parse is the shared reader's, a truncated sign-off block, two sign-off blocks in
one section, and two URLs in one block are each **could-not-read** — never a false `unsigned`
against a signed register, and never a false `claimed` picked silently from among candidates.

### It reports, and only reports

The weekly issue is the ONE thing `deskdigest` writes. Everything adjacent belongs elsewhere
and is named rather than performed:

- superseding last week's digest is a **close**, so `deskclose superseded` is PRINTED for a
  human to run and never executed;
- filing anything else is `deskfile`'s;
- the decision-SLA / ESCALATE lane is `issueboard`'s — the age column here is
  plain item age, not a second threshold drifting alongside that one.

`TestReportOnlyNeverMutates` enumerates every argv the read paths construct and fails on any
mutating gh verb, which is what makes this a property of the binary rather than a claim in a
comment. The write path itself is `gh issue create` **or** `gh issue edit`, on the tool's own
weekly issue and nothing else. Because that path is `gh` and not the checking forge library,
`--post` calls the common outbound check itself, over the title and the body, before it writes.
`--force-scan-override "<why>"` proceeds past that check, but not past the credential and
ruling-claim scan of the body that runs before it.

### Weekly lifecycle

The ISO week is the identity. `Decision digest <ISO week>` is matched **exactly**: same week
→ the existing issue is edited in place, so a Monday digest re-run on Thursday does not mint a
second one; new week → no match → a new issue. There is no fuzzy fallback, because a
near-match is a DIFFERENT week's report and editing it would overwrite a record the human may
still be working through. Two issues with the identical title is a refusal, not a coin-flip.
A closed digest for the current week is refused rather than reopened — whether the week is
still live is a judgement, and this tool renders reports rather than making them.

**A partial read still publishes.** A repo that did not answer produces a digest that names
the gap under `Read gaps` and an exit 6 that carries the same news to the caller. A partial
digest that admits it is partial beats a silent week.

## deskmerge — merge-currency, reported honestly and fixed only with permission (issue-flow brief 09)

`cmd/deskmerge` answers one question about an open PR — **is it current with `main`?** — and,
once a human grants R-5, performs the one deterministic git operation that fixes it.

```bash
deskmerge check -R <owner/repo> <pr> [--probe] [--json] [--repo-root <dir>]
deskmerge merge -R <owner/repo> <pr> [--dry-run] [--probe] [--rulings <path>]
```

**Two verbs because there are two different authority questions.** `check` writes nothing
anywhere, so it is not ruling-gated — reading is not authorship — and it is the half that is
useful while R-5 is unsigned. `merge` reads R-5's `Sign-off` line, fetches the artifact it
names, and requires the author to be the roster-pinned blessing authority. **R-5 is unsigned
today, so `merge` refuses (exit 5) before touching git and merges nothing.**

### What it can and cannot detect

The failure class next door is *individually-green PRs that are invalid against each other*,
and a checker that only looks for textual conflicts sees none of it. So the boundary is
stated rather than implied:

- **Textual**: behind-count, would-conflict and where, conflicts confined to the compiled-in
  regenerable list. Computed by a real trial merge in a detached scratch worktree.
- **CI-contract drift**: what CI machinery `main` gained since the merge base
  (`.github/workflows`, `.github/scripts`). #898 added a script plus a job that
  runs it, so any older branch fails that check with exit 127 — a merge-currency failure
  wearing a defect's clothes. Reported separately, and NOT as a failure: merging cures it.
- **Semantic collisions with no textual conflict**: only under `--probe`, which BUILDS the
  merged tree and reports the compiler's verdict. Targets are DERIVED from the merged tree —
  every Go module either side touched since the merge base — so no repo name lives in this
  source, and a tree with no touched buildable module is could-not-check, not clean. This is the #912/#913 class
  (`emit()` grew an 8th parameter on main while a green PR still called it with 7 args — zero
  conflicts, two green PRs, red main). Without `--probe`, `semanticValidity` reads the literal
  string `not-checked`; it is never inferred from textual cleanliness.
- **Not detectable at all**: a semantic collision the compiler cannot see. `docs/brief-rules.md`
  carries duplicate rule numbers 25 and 26 today for exactly this reason.

Three states throughout: **0** clean or deskmerge-fixable · **5** checked-failed (conflicted,
or a failed probe — worker work) · **6** could-not-check. An unfetchable ref, a moved head, a
missing checkout or a merged tree with no touched buildable module are each **6**, never 0.

### The zero-authorship boundary, compiled in

| Guard | Behaviour |
|---|---|
| Direction | Merges `main` INTO the PR branch only. Never pushes to a default branch, never calls `gh pr merge`, never rebases. **Merge is the human's.** |
| Two-parent | After the commit and before the push, the COMMIT is inspected: exactly two parents, parent 1 = the PR head, parent 2 = the fetched base head. A fast-forward, rebase, squash or single-parent masquerade (#72) is refused with nothing pushed |
| Conflicts | Zero hunks, or every conflicted path on the compiled-in regenerable list and resolved by re-running its generator. A MIXED conflict is refused whole — no partial resolution. Regenerated files are scanned for conflict markers before staging |
| Flip bound | A PR already flipped ready is refused: a desk merge replaces the head that the desk's own approval-at-head check is evaluated against |
| Hygiene | The merge runs in a detached scratch worktree removed on every exit path |

Every refusal above carries a mutation in `cmd/deskmerge/mutations.json`, run by `muhar` in
CI: disarm it, and the suite must redden. Eight of them survived as first written and each
got the test that catches it (docs/desk-tools-gate-bar.md §4).

## deskautolane — the auto-approve lane (ships inert)

`cmd/deskautolane` is the verb of a narrow **auto-approve lane**: a PR is admitted by
**category** — every changed path inside an area a named human opted in, no tripwire — and it
stays in the lane only while a **score**, recomputed at every gate, finds no demotion signal.
The score ejects; it never admits. An ejection is one-way. The decision logic lives in
`internal/deskkit/autolane.go`; the verb reads the forge and performs the lane's writes.

```bash
deskautolane check     [<pr>] --repo <owner/repo> [--rulings-repo <owner/repo>] [--rulings <path>] [--root <dir>] [--fpy-file <path>]
deskautolane recompute  <pr>  --repo <owner/repo> [--rulings-repo <owner/repo>] [--rulings <path>] [--root <dir>]
deskautolane merge      <pr>  --repo <owner/repo> [--dry-run] [--rulings-repo <owner/repo>] [--rulings <path>] [--root <dir>] [--fpy-file <path>]
```

**It ships inert, three ways over.** (1) The lane is CLOSED unless all four roster keys below
are set; absent is the shipped state and every verb refuses at `config` before its first forge
request. (2) Every write — the `auto-lane` admission label, and the ejection's label swap,
single marked comment and `autolane:eject` audit line — requires the **enactment gate** to
hold; an empty `R-8` Sign-off line refuses `ruling-unsigned`. (3) This release carries **no
merge mutation**: `merge --dry-run` evaluates the whole chain and prints
`dry-run: would merge <head> into <base> (merge commit)`; `merge` without `--dry-run` refuses
at `merge-write` after every condition held.

**The enactment gate.** Every step must positively hold, and an unreadable step is
could-not-check: (a) the rulings register (`--rulings`, default
`docs/streams/issue-flow/rulings.md`, which must match `docs/streams/**/rulings.md`) is read
**through the forge**, from `--rulings-repo` (default `--repo`, same owner, in the desk repo set)
at that repo's **default branch** — never from the caller's worktree, which may be a checkout of
a PR head; (b) its `R-8` Sign-off line names one comment permalink on a thread **in that same
repo**, and on the **one configured sign-off thread** (`ASSAY_AUTOAPPROVE_SIGNOFF_THREAD`),
which must be an **issue** — a comment on any other thread is refused, a pull-request permalink
is refused (a pull-request thread's comment listing can stop before its newest comments, which
(f) must see), and an unset thread is could-not-check; (c) the fetched
comment's author is a forge `User` (never an App or Bot) and the roster-pinned blessing
authority, login and numeric id; (d) its body's **first non-empty line** is `Enact: R-8` typed
bare — exactly those bytes from the first column, not quoted, indented, fenced or backticked —
(this first-column rule is stricter than a ruling text that ignores leading whitespace: the gate
refuses an indented line such a text would accept, and the two must be aligned before the ruling
is signed) and no word from the rejection/negation lexicon appears in it (`rejected`, `not accepted`,
`do not`, `revoked`, `withdrawn`, `declined`, `vetoed`, `rescinded`, ...; a word lexicon, not a
reading of intent) — a rejection recorded on the Sign-off line, or an unrelated comment by the
same human, enacts nothing; (e) the comment was **created after the latest change to R-8's
text** above its Sign-off line **that the register's path history records**. The gate walks the
register's path history at the default branch (one page of 50 commits), passes over commits that
changed only the Sign-off line or another ruling, and takes the `merged_at` of the change that
merged the last recorded text change into the default branch (the latest, if several did) —
never a commit date. A recorded text change with no merged change behind it is refused; a
history page that ends before the change, or any read that fails, is could-not-check; (f) the
comment is the blessing authority's **newest acceptance on the sign-off thread** — a later
acceptance by the same authority supersedes it, and a superseded acceptance enacts nothing. The
whole thread is read: the issue listing is walked to its end, and a listing the forge cannot
complete is could-not-check. A later comment by the authority counts as an acceptance here even
when its `Enact: R-8` line is indented — a wider reading than (d), which only refuses more. The
signing order this admits: the ruling's text merges, then the acceptance comment is posted on the
sign-off thread, then a PR fills the Sign-off line.

**What the time check cannot see.** The forge's path history is simplified: when a merge commit
leaves the register byte-identical to one parent, the other parent's line is not listed, text
changes included. A merge that restores an old register (an old PR head, Sign-off and all) can
therefore hide the text change it reverts, so the anchor falls back to the older text's merge.
Step (f) refuses that restore when the authority accepted the newer text on the sign-off thread.
An older acceptance revived with no later acceptance on the thread is a known residual. It must
close before the lane gains a merge write.

**`--dry-run` writes nothing.** When the category or the score fails, `merge --dry-run` prints
`dry-run: would eject: <reasons>` and exits 5 with no label swap, no comment and no latch;
`merge` without `--dry-run`, like `recompute`, performs the ejection.

`merge` evaluates, in a pinned order: `caller-role` (the `review-desk` loop, whose App is
the reviewer role), `config`, `app-token`, `pr-open-ready`, `prior-ejection` (the latch: the
local `autolane:eject` audit line OR the reviewer App's marked ejection comment on the PR, so a
second host or a fresh `HOME` still sees it; with neither set, an unreadable half is
could-not-check), `area-admit` (including: the PR's base must be the repo's default branch),
`score`, `reviewer-approved` (at the current head), `checks-green`
(latest run per check name, plus every required context present), `mergeable`, `hold-until`
(no unlifted `Hold-until: #N` line in the description), `lane-armed`
(kill switch, kill signal, daily cap), `ruling-signed`, `head-stable` (which also re-reads
the description's hold).

**Category tripwires** (never scored): an author other than the roster's worker App; no single
`Brief:`/`Issue:` trailer; any changed path outside the repo's opted-in globs; any stream brief
file (`docs/streams/**/brief-*.md`, compiled — no opt-in can reach one); any other
**never-admit** path, also compiled: a rulings register (`docs/streams/**/rulings.md`),
`.assay-surfaces`, and agent-instruction files (`CLAUDE.md`, `AGENTS.md`, `SKILL.md` at any
depth, `.claude/**`, `.mcp.json`); a risk-classed diff; a
`surface:core` label or a changed path matching the default branch's `.assay-surfaces`; no
`.assay-surfaces` on the default branch (no declared surfaces is never read as safe); a
`Security-Review: fail` anywhere in the reviews array; anything unreadable.

**Score signals, version 1** (each 0/1, the score is their count; a score above the eject line
ejects): `review-rework` (any CHANGES_REQUESTED in the reviews array, any head, any identity),
`ci-nonsuccess` (the latest run per check name, judged by `deskkit.ConclusionGreen` — the set
deskflip's checks-green gate now delegates to; a pending or empty rollup is could-not-check,
never this demotion), `push-after-request`, `size-large` (`size:L` fires whoever applied it;
any other reading needs exactly one `size:` label applied by the reviewer App — absent, several,
or set by another identity is could-not-check), `model-unstamped`, `unreadable`. An input that could not be read, and nothing else, is
could-not-check (exit 6) and is not latched as an ejection.

**Kill signal.** `--fpy-file` names the harvested per-class first-pass-yield file; its
`auto-lane` class carries `n` and `firstPassYield`. Fewer than 10 lane merges reads `early`
(the lane runs on the ejector and the daily cap alone); at 10 or more, a yield under the floor
reads `lane: hold (fpy <x> < floor <y>, n=<n>)`. The file absent or unreadable is
`lane: hold (could-not-check)` — never healthy.

The roster keys (`~/.config/assay/roster.env`; file-only, never the environment):

| Key | Value |
|---|---|
| `ASSAY_AUTOAPPROVE_AREAS` | comma-separated `<owner>/<repo>:<glob>:<login>` — one glob per entry (the `.assay-surfaces` subset, a literal first segment), the login the blessing authority or a trusted human who opted the area in. An entry whose glob can reach a declared surface, a risk-classed path or a stream brief file or another never-admit path refuses the lane |
| `ASSAY_AUTOAPPROVE_EJECT_LINE` | integer in `[0, 5]` — a score above it ejects |
| `ASSAY_AUTOAPPROVE_FPY_FLOOR` | decimal in `(0, 1]` — the kill signal's first-pass-yield floor |
| `ASSAY_AUTOAPPROVE_DAILY_CAP` | integer in `[1, 100]` — lane merges per repo per UTC day, counted from `autolane:merge result=ok` audit lines |
| `ASSAY_AUTOAPPROVE_SIGNOFF_THREAD` | positive integer — the ISSUE number, in the rulings register's repo, of the ONE thread the acceptance comment must sit on (a pull-request permalink is refused). Optional to load; unset, the enactment gate is could-not-check, so nothing is enacted |

All four absent is CLOSED; any subset set without the rest refuses. There is no default value
for any of them that opens the lane. The sign-off thread is not one of the four: set alone it
opens nothing, and set to anything but a positive integer it refuses the lane. statusgen
recognises all five keys and consumes none.

Not in this release: the merge mutation itself (a forge operation), the ready-flip and
verdict-post recompute hooks in `deskflip` and `deskpost`, the sticky `lane-disarm` issue
filing and its human re-arm, and the main-red attribution input to the kill signal.

## deskevidence — Evidence commits as the verifier App

`cmd/deskevidence` commits an Evidence row (or a whole brief file) via the GitHub
**Contents API** as `assay-verifier-app[bot]`, replacing hand-editing + `git commit` in the
verify-desk loop.

```bash
deskevidence <owner/repo> <branch> --evidence-file <repo-path> [--brief-path <repo-path>]
```

**A Contents-API commit is not a local commit.** The PUT carries the branch, so the commit
lands on the **remote** branch as soon as the call returns: there is nothing left to stage
and nothing left to push, including on `main`. Three gates follow from that, all refusing
(exit 5, audited) **before any network call** — the first two added by #1282, whose tool
half reached this repo without them:

- **C-4 repo set.** `deskevidence` was the only outward-writing desk command with no
  `deskkit.IsAllowedRepo` check, so a typo'd or hostile `owner/repo` reached the App-token
  commit path unchecked. It now gates on the same compiled-in set as every other tool.
- **`main` / `master`.** Never written unless `VERIFIER_MAIN_OK` is exactly `1` — the same exact-`1`
  convention as the kill switch (`internal/deskkit/killswitch.go`), so `VERIFIER_MAIN_OK=0`
  reads as off and behaves as off. Unset, empty and any other value all fail closed. The
  comparison strips a leading `refs/heads/`, so `refs/heads/main` cannot walk past it. Any
  other branch needs no sanction. An unsanctioned landing is refused without `--root`; with it,
  the draft route below applies.
- **`STATUS.md`.** Refused on **every** branch, for both `--evidence-file` and `--brief-path`.
  `STATUS.md` is generated and main's CI is its single writer. Since the gate above makes
  `main` a *sanctioned* channel and `VERIFIER_MAIN_OK` is set routinely in the verify-desk
  window, one coarse env var must not also open `main` to a generated file. The refusal keys
  on the basename, so `docs/…/status.md` and `STATUS-notes.md` still commit normally.

**Draft route for a human-gated default branch.** With `--root` and no sanction, an Evidence
row or an outcome record aimed at `main` is written to a side branch `evidence/<file>-<digest>`
cut from it, and a draft change (with its merge-hold) is opened under the verifier App. The
`main` head is never written. The command prints the side branch: pass it in place of `main` for
further landings of the same run. A re-run of the same landing does not rewrite the branch; it
opens the draft if none is open. `--flip-verified`, `--remove-superseded` and a verified outcome
record need the branch that already holds their Evidence and stay refused on `main`.

A `--dry-run` is never refused by this gate. Where a real run would be refused (no `--root`, or
`--flip-verified` / `--remove-superseded` on `main`), the dry run prints
`dry-run: a real run would be refused: …` ahead of its plan and previews the landing on the named
branch. It writes nothing, and the draft route's backstop still refuses any write naming the
gated branch. Such a dry run is a preview only, not evidence the real landing would pass.

Two more gates, added after three same-day main-red episodes traced to a `deskevidence`
landing with no pre-commit check that the landed content was clean:

- **`docs/streams/` scoping.** The target path (`--brief-path` when set, `--evidence-file`
  otherwise) must resolve under `docs/streams/` — checked on its `path.Clean` form, so an
  absolute path or a `../` traversal escape is refused the same as a plain stray root file.
  Catches the "landed outside `docs/streams/`" shape: a stray file committed by
  `deskevidence` outside the tree the tool exists to write to.
- **Outcome records.** A target under `docs/streams/verify-outcomes/` is refused before mint and
  before any forge call: `--outcome-record` is the only route that writes a record, because it is
  the one that checks it (#9565).
- **Stale brief.** Without `--brief-path` the local file replaces the whole target. When the target
  is a brief already on the branch, its text outside `## Evidence` must equal the branch's copy, or
  the landing is refused before the write. A run admitted on an older version of the brief therefore
  cannot put the old text back; land its rows with `--brief-path` (#9565).
- **Removed lines.** Without `--brief-path`, a landing on a brief must still hold every non-blank
  line the branch's copy holds under `## Evidence`, and a landing on a stream `README.md` with no
  briefs-table markers must still hold every non-blank line of the branch's copy. Lines are compared
  whole, so an edited line counts as removed, and an equal row count does not satisfy it. On such a
  README, `--row <first cell>` permits the named row's table line to change, not to disappear.
  Otherwise the landing is refused before the write. `--allow-shrink` is the explicit way past this
  refusal; it does not lift the **Stale brief** one (#9677).
- **statusgen PROBLEM-diff.** Before the write, `deskevidence` runs the pinned
  `statusgen --root <dir> --lint` against the landing worktree (`--root` when given, the
  process cwd otherwise) as it stands, stages the pending write locally, runs `--lint`
  again, and refuses (naming the PROBLEM lines) if the landing would introduce any PROBLEM
  not already present — a pre-existing red elsewhere in the repo never blocks a clean
  landing, only a PROBLEM this write would add. The local stage is always reverted before
  return; the real commit still rides the Contents API. An introduced PROBLEM's own
  `../<repo>/` sibling-path hint (statusgen's own wording) is passed through unchanged, never
  re-summarised. Mirrors `deskpreflight`'s own `statusgen --lint` shell
  (`cmd/deskpreflight/main.go`) rather than reinventing it. statusgen not being on PATH is
  Unverifiable (exit 6), never a silent pass.

### `--outcome-record` — one file per verify outcome (#882)

```bash
deskevidence <owner/repo> <branch> --outcome-record <local-file>
```

Mutually exclusive with `--evidence-file`/`--brief-path`. Retires the shared appended
`docs/streams/verify-outcomes.jsonl` log: every verify Evidence PR used to append one line to
that ONE path, and the forge merges pull requests server-side with no `merge=union` driver, so
each landing turned every sibling Evidence PR touching that path CONFLICTING. Instead,
`--outcome-record` reads one JSON object from `<local-file>`, computes the target path with
`deskkit.RecordName` (a pure function of the record's own bytes:
`docs/streams/verify-outcomes/<stream>/<NN>-<YYYYMMDDTHHMMSSZ>-<digest12>.json`), and commits a
NEW file there. Two concurrent landings only ever pick the same path when they carry
byte-identical content — the same outcome — and two identical adds merge cleanly with no driver.

**Evidence/run binding.** Every new record must name the full Evidence commit SHA. The
brief at that commit and on the target branch must be identical, preserve the admitted
plan, and carry this admitted run's exact `Verification-Attestation` line inside Evidence.
An older run, a stamp in a code example, or a refused Evidence write cannot back an outcome.
Missing/mismatched Evidence is refused before the record write; unreadable Evidence is
could-not-check. Existing byte-identical records remain idempotent no-ops.

Records are **immutable**: an existing path with identical bytes is a noop; an existing path with
different bytes is refused (exit 5) — a correction is a NEW record (a fresh `ts`, hence a fresh
digest and path), never an edit of an existing one. The verified-outcome closure gates
(`guardVerifiedOutcomes`, `gateVerifiedSidecarLanding`) apply to a `verified` record exactly as
they applied to an added log line; `verify-fail` is never gated.

**`--dry-run`** (#4554). With `--outcome-record`, plain or with `--outcome-only`, `--dry-run`
runs every gate the real landing runs (parse, admission, `evidence_withheld`, wake, Evidence
binding, immutability read, closure, attribution, receipts), then prints the planned target
path, branch and record digest and exits 0. It makes no commits-API write and spends no write
budget. Before #4554 this route parsed `--dry-run` and ignored it, so a dry run committed the
record for real.

**`deskevidence check <record-file>`** (#8548). The offline pre-check for a hand-written record.
It runs the same code the landing runs on the record's own bytes: JSON and keys, `brief`, `ts`,
`outcome`, the run's join keys, `attempts`, `row_results` and row counts, `sha` when present, and,
for a `verify-fail` or `blocked` record, `blocker_kind`, `blocker_ref` and the wake receipt. It
reads that file only: no token, forge, admission or write. It stops at the first refusal and
prints the landing's own message (exit 5; exit 6 when the file cannot be read). A record with no
`sha` passes and the `sha` is printed as owed, since the record can be written before the Evidence
commit exists. A pass is **not** a landing verdict: `--dry-run` above remains the route that runs
every gate, and it needs the admission, the forge and the landed Evidence commit.

**`--remove-superseded <record> --superseded-by <newer>`** (#4823). The sanctioned way a
verify-outcome record leaves the tree. No gate enforces that: a reviewed pull request that
deletes a record still merges, so what binds a desk is the verify-desk rule (never remove a
record with a local commit) and review. Both paths must be outcome records under
`docs/streams/verify-outcomes/` for the same brief slot, each path must be the one its own
bytes derive, and at the pinned branch tip the newer record must be the one the latest-per-brief
reading selects. Any other path, a record that is not superseded, or a newer record for another
brief is refused (exit 5) before any write. The removal runs the same admission, identity gate,
public-repo gate and attestation as `--outcome-record`, then lands as one conditional forge
deletion pinned to both the record's blob and the branch head, so the commit is forge-signed
and never a local commit. `--dry-run` prints the plan and writes nothing.

**Flags a route does not read are refused.** Each landing shape declares the flags it honours.
A flag set on the command line that the selected shape does not read (for example
`--append-only`, `--allow-shrink` or `--row` with `--outcome-record`) is refused (exit 5) before
mint or any forge call. Before #4554 it was accepted and ignored.

**Committed closure history.** A new `verified` outcome runs full lint, identity attribution, the pending-record lint diff
and closure acceptance in a disposable checkout of the exact target commit.
The existing `statusgen brief --check-verified` call also requests
`--check-attribution`, checking this closure through statusgen's canonical actor
policy and judge. This requires a paired statusgen release with that capability;
an older binary's unknown-flag error is could-not-check, with no fallback.
The admitted home keeps its original detached HEAD; its refreshed brief and stream
README must match the landed commit byte for byte. Fetch the target branch and
`origin/main` before publication: missing local commit history or baseline is
could-not-check, never a fallback to the admission history.

GitHub commits the record with an atomic `expectedHeadOid` condition on that
same inspected parent, retaining destination revision and append-only checks.
A moved branch, unreadable receipt or mismatched parent requires reconciliation;
there is no retry with a newer mutable head. The current GitLab writer supports
only file revisions, so it refuses these pinned verified outcomes before writing.
Non-verified outcomes and ordinary Evidence retain their existing publication paths.
Shared appended JSONL publication remains refused; its retained closure parser
is tested against the same pinned-history contract.

**Receipt validation.** For a record carrying `wake_schema: "verify-wake-v1"`, the writer
additionally refuses (exit 5, naming the field) the three recurring defects reviewers kept
bouncing Evidence PRs for:

- `inputs` must name every backticked path the brief's `## Context` `files:` block declares —
  read from the brief AT the record's own `sha`, never the working tree — with one `file:<path>`
  key per declared file (or one nested under a declared directory); a path absent at that sha (a
  `(planned)` deliverable) is not required. A `../<sibling>/` declaration is covered by its
  `repo-source:` pin, or in a single-repository run by its `declared:<decl>` = `unbound` marker
  (see **Context `files:` shapes a verifier home records** below).
- `blocker_ref` must be an actual reference — `#<N>`, `<owner>/<repo>#<N>`, or a forge issue/PR/run
  URL, parsed and read through the configured forge API — never free text or an `action: …`
  sentence.
- the brief's own `file:<path>` revision must equal the SHA-256 of the brief AS IT LANDS on the
  target branch (which already carries this very landing's own Evidence append), read from the
  forge — never the pre-Evidence copy a receipt might have hashed at wake-evaluation time.

An unreadable brief, forge read failure, or any other could-not-check condition in these checks
is exit 6, never a silent pass.

**Join keys, required receipt and redaction.** A `verify-fail` / `blocked` record must carry a
complete verify-wake-v1 receipt (the writer names the first missing field: `wake_schema`,
`receipt_id`, `blocker_kind`, `wake_predicate`, then the predicate's own input), and a record
claiming `verify-wake-v1` also carries the run's join keys. Details are in the stream's
`verify-wake-v1.md`; the writer's behavior:

- **Input shape (exit 5, naming the field, no forge read).** `prs` is a list of
  `{repo, number, merge_sha}` (repo `<owner>/<name>`, a JSON integer number >= 1, a lowercase full
  object name), or `prs: []` beside `prs_unknown_reason: "no-pr-delivery"`; `verifier_tier` is
  `any` or `strong` (never a model name); `started <= finished <= ts`; `row_results` covers all
  `rows_total` rows and its `pass` count equals `rows_passed`; `dispatch_ref` matches
  `<claim_key>@<YYYYMMDDTHHMMSSZ>.<12 lowercase hex>`. `withheld` and `dispatch_ref_sha256` are
  never valid input. A record that repeats a key, or spells two keys alike but for letter case,
  is refused.
- **Order.** Shape checks run first, then admission on the submitted record's target (a caller
  that is not admitted triggers no read the record names), then the `verifier_tier` check against
  the admitted binding, then the record-driven forge reads, then the redaction. The redacted
  record is re-named and must still be the admitted target (brief and `ts` byte-equal, final path
  admitted by the receipt) or the landing is refused with nothing written.
- **Dereference (exit 5 per failure, exit 6 when unreadable).** Each `prs` entry must exist, be
  merged, have `merge_sha` as its merge commit, and be in the record's history: on GitHub an
  ancestor of the record's `sha` (same repository) or of the other repository's default-branch tip;
  on GitLab, merged into the default branch no later than `ts` (a weaker check; the compare read
  is deferred there). The canonical repository spelling comes from the forge's change URL.
- **Redaction (every record, before the outbound scan).** From the live visibility of the
  register: private keeps `prs` in clear and replaces `dispatch_ref` with `dispatch_ref_sha256`;
  any other register keeps an entry in clear only if its own repository is exactly `public`
  (else `{withheld: sha256("<repo>#<number>@<merge_sha>")}`) and drops `dispatch_ref`. An
  unreadable visibility is exit 6. The register's visibility is read at write time only, so a
  private register made public later still carries its earlier records in git history.
- **References in any record.** Every other value that refers to a repository (`owner/repo#N`,
  `owner/repo@commit`, a forge page, or `owner/repo` alone; at any depth, under any key) stays in
  clear only when that repository is the register or exactly public. Private, internal, unknown
  and unreadable ones become `withheld`. A private register keeps them all. The same check
  (`deskkit.HideReferences`) covers run, state and delivery records of converted streams; a
  rewritten record gets the file name of its new bytes. Keys are not rewritten.

**Class guard.** `deskevidence` refuses (exit 5) ANY write to a file matching
`docs/streams/*.jsonl` — not just `verify-outcomes.jsonl` — naming #882: a shared appended log is
exactly the shape whose server-side merge conflicts every sibling PR that touches it
concurrently, and the class must not reopen through a sibling log (the `repair-obligations.jsonl`
projection included — its own real sink stays a dry-run, so arming it as a shared appended file
would fail this guard red, forcing the same per-file layout at that time).

**Migration.** `statusgen migrate records-v1` turns a stream's results, the lines of this log
included, into its records.

**The `flock`** (the third of #1282's guards, ported in #227).
`cmd/deskevidence/writeflow.go` now holds a `syscall.Flock(…, LOCK_EX|LOCK_NB)` over the
whole C-5 window — `AllowWrite → commitFile → audit append` — on the same
`~/.config/assay/audit.lock` as `deskpost` and `deskrelease`, so all three serialise
against each other over the one `audit.jsonl` they share. Before it, two concurrent
invocations each read a budget below the cap and both committed; measured, seeding
`RateLimitPerPRPerHour-1` charged entries and holding one invocation inside its PUT produced
**two commits and 11 charged writes against a 10 cap**.

**The window is the write, not the run** (#5023). The lock is taken by
`ac.enterWriteWindow` immediately before the budget read and held through the conditional
forge write and the audit append; preparation (admission, remote snapshot, closure and
decision-gate reads, the statusgen PROBLEM-diff) runs before it, so one landing's lint no
longer holds the lock every other desk writer waits on. The remote target stays protected by
the write itself, which is conditional on the blob preparation read: a target changed after
preparation refuses with no write (`TestEvidenceSnapshotConcurrentFileEditRefuses`,
`cmd/deskevidence/snapshot_test.go:122`), and an unrelated commit on the branch is still
accepted (`TestEvidenceSnapshotUnrelatedCommitDoesNotConflict`, `snapshot_test.go:138`).
Capability preflight (`RefuseIfTreeV2BelowV1`) reads only the local tree and the tool version,
so it runs under the preparation lock; its refusal row is appended under the audit lock.
Preparation stages content
into the landing root, so it keeps its own exclusion: a per-root lock
(`~/.config/assay/evidence-prep-<hash>.lock`) that serialises two landings on the SAME root and
never two on different roots. The lock is keyed on the PARSED `--root` (either spelling the
flag package accepts; a repeated `--root` is refused) and on the root admission names for the
staged gates, each made canonical (absolute, symlinks resolved, then the directory's device and
inode, or a case-folded path where those are unavailable), so two spellings of one directory
take one lock (`TestDashRootTakesPrepLock`, `TestRecasedRootTakesPrepLock`,
`TestRepeatedRootRefused`). A preparation lock that stays busy is contention, the same class
as a busy audit lock (#6227): it is neither charged to the budget nor counted by the circuit
breaker (`TestPrepBusyIsContended`).

**The write window re-reads what preparation read.** Preparation holds no audit lock, so the
write does not trust its reads: in `enterWriteWindow`, after the audit lock and before the
budget, every input the write relies on is re-read through the uncached forge and a change
refuses with nothing written. These are the admission (attestation, trust, labels, the home and
tracking checkouts), the local evidence input (pinned by SHA-256 at preparation), visibility,
the on-behalf-of principal, the board and what the decision-gate verdict rests on; on the outcome path, the
record bytes, the join facts and their redaction, visibility, the principal and (for a
branch-tip binding) the Evidence and observation bindings. The expensive staged gates (the
statusgen PROBLEM-diff, verdict and sidecar checks) stay in preparation, their inputs pinned
by those re-reads (`prepwindow_test.go`).

**The decision gate is judged once, in preparation** (#10475). It reads the whole board at two
commits, which takes more than a minute on a large tree and a busy computer, so it has its own limit
there of 5 minutes (`decisionGateLimit`), while nobody waits for the audit lock. A run that is still going
then is killed and is could-not-check. A clean run leaves what it was judged on: every answer of the forge, the
roster, origin, and the clones and boards beside the landing home. To that `deskevidence` adds a digest of the write, the file it
replaces, the branch's board files, the records that land with it, and the home's commit. The write window compares
all of it (`statusgen gate-inputs`) and does not judge again. Something that changed refuses, and something that
cannot be compared is could-not-check: run the landing again, and preparation judges what is there then.
On a repository where pull requests or the clones beside the home change all the time, a landing can
be refused for a change that would not have altered the verdict. `deskevidence` needs the `statusgen` of its own release for this
(`gateinputs_test.go`).

A run that ends before its write window (refusal, noop, dry-run)
takes the audit lock only for its one audit append. `TestBudgetOnlyInWriteWindow` fails any
budget spend or audit-lock acquisition outside that window. The two locks share ONE 60s wait
budget per run, so a refusal never waits twice: a run whose write-window lock (or preparation
lock) stayed busy makes a single attempt at the audit lock for its refusal row and, failing
that, appends it unlocked. `TestAuditWaitIsBounded` and `TestPrepRefusalWaitsOnce` pin the
upper bound.

**`deskpost` and `deskrelease` hold it for the write only, too.** Both used to hold the lock
across every forge call, so commands on one host ran one behind the other and, past about eleven
`deskpost ready` at once, gave up with exit 6. Now each runs in two steps
(`cmd/deskpost/writeflow.go`, `cmd/deskrelease/writeflow.go`):

1. *Prepare, without the lock.* The verb's checks run on reads issued side by side
   (`cmd/deskpost/evidence.go`). Nothing is written. The checks keep their order, so the refusal
   reported is the same one when several apply. A run whose budget is already spent skips this
   step and makes no request.
2. *Land, under the lock.* Ledger read, budget check, duplicate check, last reads, the write (for
   `ready`, also the post-flip merge check), the audit append. The same verb body runs again here,
   on the ledger as it is now.

Both steps read the whole ledger, and the second sees every row written by then
(`deskkit.LedgerReader`). It parses only what it cannot prove unchanged: the live file's earlier
lines are kept if their bytes still have the same SHA-256, a closed segment if it is the same file
with the same size, modification time and change time and had been left alone for a minute before it
was first read. Anything else, and every closed segment on a platform without change times
(Windows), is parsed again.

What preparation found is used under the lock only if nobody was in the way. A run that found the
lock busy, or finds a new ledger row for its change, makes every forge read again under the lock and
decides again (`attempt.refresh`; a `--dry-run` only as said below), so a head that moved meanwhile gets a fresh decision
(`TestQueuedReadyDecidesOnWhatIsThereNow`), and so does a refusal: the approval that was missing
may be what the run ahead posted (`TestQueuedRefusalIsDecidedAgain`). A login that failed before the
wait is tried again as well (`TestQueuedRunLogsInAgainAfterAFailedLogin`). A login that worked is
handled per forge. The GitLab token is read from its file again, for the reads and the write alike,
because `desktoken` ends the old one whenever it makes a new one
(`TestQueuedGitLabRunWritesWithTheNewToken`); without a usable file the run refuses. On GitHub the
run keeps the token it has, so a login that is down after the wait does not stop it
(`TestQueuedGitHubRunKeepsItsLogin`).

**The last reads start when every other read has answered.** Reads side by side are not all as old
as each other, so what a run decides on last is never in the same batch as the rest, whether it
waited for the lock or not (`TestLastReadsStartAfterEveryOtherRead`). `ready` asks for the comments
after its checks, and then for the change and its reviews; `review` ends with the change and its
reviews, and `comment --head` with the change. If the change is the slower of the last two, the
reviews are read once more. This costs a request's time or two per run under the lock. Putting
these reads back into the batch flips a change whose head moved, or that got a hold, while its CI
was being read.

The outbound-write check of the caller's text is decided once per attempt, so the house callout is
asked once for it however often the body runs. Its notices, messages and audit rows are written by
the pass under the lock (`deskkit.DecideOutbound`): a refusal by the callout is one
`outbound_callout` row, as the circuit breaker counts them (`TestCalloutRefusalIsReportedOnce`), and
a run that gives up on the lock leaves only its own row. The text that goes out is checked again at
the write.

A `--dry-run` makes no request under the lock, unless its answer is more than five seconds old by
the time it gets the lock or its change has a new ledger row.

While it prepares, `deskpost` takes the requests it sends beside its first from the host's shared
places (`forge-reads/`, 8 of them), like the other commands that read ahead, so all of them stay
under GitHub's limit of 100 simultaneous requests on one token. With none free it reads one request
at a time; it is not refused. The run that holds the audit lock asks for no place, because every
other writer waits for it: it has at most 12 requests open (`TestReadsWithoutAFreePlace`). With C
commands running that is C + 18 requests at most. The advisory size and surface labels are
applied after the audit row is written and the lock is released
(`deskpost-labels-N.lock` keeps two runs on one change apart).

Two details are load-bearing and easy to undo:

- **Defer order.** `ac.releaseAuditLock()` is registered BEFORE the deferred audit append, so
  (Go runs defers LIFO) it runs after it. Swapping them puts the append outside the
  critical section, which is the exact window the lock exists to close. Guarded at source
  by `TestDeferOrderIsSourceGuarded` — the swap is not observable from a behavioural test
  (the gap is microseconds), so a source guard is the only thing that catches the refactor.
- **It is a lock, not a retry.** The second caller does not lose a race and try again; it
  waits, then re-reads the ledger the first caller actually wrote. A lock it cannot get
  inside 60s of waiting in total (one budget across the preparation and audit locks) is Unverifiable (exit 6) — never "assume free" (C-10). A retry loop would
  only make the double-spend rarer. `TestContendedLockTimesOutUnverifiable` holds the lock
  from a second file description and pins both halves: it waits, and it then refuses.

Two limits, so the guarantee is not read as more than it is:

- **`flock` is per-host.** Two desk sessions on machines that do not share the filesystem
  do not serialise against each other. Each also writes its own `~/.config/assay/
  audit.jsonl`, so the rate-limit ledger they are protecting is per-host too — the lock is
  exactly as wide as the thing it guards, and no wider.
- **The holder's in-process forge requests and its decision-gate child are bounded.**
  Every forge request in the write window runs inside the critical section: the window
  rechecks' re-reads through the uncached forge (the re-admission, the board re-read, the
  visibility read and, on the outcome path, the join-fact and delivery-PR re-reads and, for a
  branch-tip binding, the Evidence and observation binding re-reads), the comparison
  of what the decision gate was judged on, then the forge write and the attribution read. Each
  in-process request gives up after 30 seconds (`deskkit.ForgeRequestTimeout`): the GitHub
  backend's REST client and its diff read, the GitLab client, and the clients `deskpost` and
  `deskrelease` use for their own forge calls all carry that per-request bound, and a client a
  caller injects with its own non-zero timeout keeps it. The comparison is
  not an in-process request: it is a `statusgen gate-inputs` child process that asks the forge
  again. It is killed after 28 seconds, and with the drain of its output that is half of `lockWait`
  (60s), the longest that another desk writer waits for the lock. The kill is could-not-check. `TestNoUnboundedForgeClient`
  (`internal/deskkit/forgetimeout_test.go`) is a source guard behind the shared helpers: a
  pattern scan of the forge library, the credential package and the lock-holding tools for
  the common deadline-free client shapes and for an `io.ReadAll` whose error is not checked,
  not a proof that no other construction exists, and it does not see the child process.
- **Failure mode: refuse, never proceed.** A lock that cannot be acquired — for any reason,
  including the run's single 60s wait budget — returns `Unverifiable` from `enterWriteWindow` before the
  budget is read, so nothing outward happens and exactly one audit line is
  written. There is no arm that degrades to "proceed unserialised", which would be worse
  than no lock because it would report success.
  `TestLockFailureStillWritesOneAuditLine` and `TestContendedLockTimesOutUnverifiable` both
  assert `putCalls == 0` alongside exit 6.

**Installation discovery, and the attribution post-condition** (#228). The
verifier App's installation is resolved at runtime from
`GET /repos/{owner}/{repo}/installation`, authenticated with the App's own JWT — so the
installation cannot belong to a different App by construction. It used to be a hardcoded
table returning `100000001` / `100000002`, which are the **reviewer** App's installations
(`gh api /orgs/medici-finance/installations`: `assay-reviewer-app id=100000001`,
`assay-verifier-app id=100000003`) and are still hardcoded verbatim in
`cmd/deskpost/github.go`. `VERIFIER_INSTALL_ID` still overrides; there is no silent
fallback, and `TestInstallForOwnerIsGone` fails if a corrected constant is ever seated
back into the package — a right constant is the same class of bug as a wrong one.

That source guard is necessary but not sufficient: it greps for the two reviewer literals,
so a fallback to any *other* ID is invisible to it. Two things cover the rest.

`TestLookupFailureFailsClosed` covers it behaviourally, across **all six** ways
`resolveInstallID` can fail: an unbuildable request, a transport error, 404, a non-2xx, an
unparseable body, and a body carrying no id or `0`. Each asserts **zero mint attempts**,
which is the load-bearing assertion. The exit code is not: a build that fell back to a
wrong ID also exits 6 (the mint is rejected), so only *which installation was tried* tells
fail-closed apart from fell-back-and-got-caught.

It covered two of the six until #406 R-1a, and the reason is worth stating: the
fixture could only script an HTTP *status*, so the four branches that never see a usable
response were unreachable from a test, and a fallback seated in any of them left the whole
package green. `fakeGH` now also carries `lookupHijack` (drop the connection) and
`lookupBody` (a raw 200 body); the sixth arrives through an unparseable `apiBaseURL`.

`TestResolveInstallIDHasNoSilentFallback` covers the branch that does not exist yet, which
no behavioural test can: it walks the AST and requires every return in `resolveInstallID`
to be either `return "", <non-nil error>` or an ID from one of exactly three sanctioned
sources (the `VERIFIER_INSTALL_ID` override, the process cache, GitHub's parsed answer).
Adding a fourth source is then a deliberate edit to a named allow-list, in a diff.

Landing receipts separate `WriteFileResult.ContentID`, the opaque file precondition, from
`CommitSHA`, the exact commit created by the write. GitHub supplies `content.sha` and
`commit.sha` separately. GitLab uses one Commit API action with the existing file's
`last_commit_id` and optional `start_branch`, and takes the commit id from that write's
response. Neither backend infers a commit from a blob digest or a later branch head.
Both Evidence and outcome-record landings, direct or through a draft change, dereference
the exact receipt as a commit before checking attribution. Missing or unresolvable commit
identity is could-not-check (exit 6). A resolved account that contradicts the verifier
binding also fails, even when the write response display-author matches. Successful output and the audit carry the full commit
id for ancestry joins. A backend noop reports only the content id and creates no commit.

After the PUT, the commit GitHub actually created is checked: `commit.author.name` must be
`assay-verifier-app[bot]`. Three states, not two — matches → ok; a **different** name →
Unverifiable (exit 6), naming what landed, because a Contents-API commit is already on the
remote and a silent exit 0 is how Evidence signed by the wrong identity gets counted as
verify-desk output; **no** name in the response → warned on stderr and recorded in the
audit as `attribution=could-not-check`, exit 0, since an unreadable author is not evidence
of a wrong one.

Otherwise it inherits the usual plumbing: `Guard` first (C-6), `BodyCheck` over the content
that would be committed (C-3), idempotent noop when the remote already holds that exact
content, `AllowWrite` (C-5) charged only once the write is actually attempted, and one
audit line per invocation.

**Block-level idempotency (`--brief-path`).** The file-level noop above is not enough for a
brief merge: a fresh verifier run whose Evidence block equals the one already standing is
otherwise appended again, and the brief grows a duplicate. So before the shrink guard and
without a second fetch, the merge checks block equivalence — after normalising line endings
to `\n`, trimming trailing whitespace per line and dropping trailing blank lines, the fresh
block is a **contiguous substring anchored at the end of the brief's `## Evidence` section**
(the most-recently-appended block sits there). When it matches, the run is a no-op:
`noop: Evidence block already present in <path> on <branch> (sha <short>)`, audited `noop`,
exit 0, nothing committed. Equivalence is deliberately narrow — no "same commands", no "same
runner": a re-run on a different date or with a different runner is new evidence and lands.
A partial re-run (a prefix of the standing block), a block differing by one character, and a
superset that adds new rows are all new content and still land.

**Row-scoped README landings (`--row`).** A whole-file Contents-API PUT
has no notion of a table region: it commits whatever content it is handed, byte for byte. A
stream README's generated Briefs table (the `<!-- statusgen:briefs:begin/end -->`
marker-wrapped region `statusgen regen --readmes` maintains) is shared board state — every
verify-desk landing that touches the README reads and writes the WHOLE file — so a landing
built from an even slightly stale local copy silently reverted every OTHER row the copy had
not yet seen. A board row that had just been corrected was put back to `todo` forty-nine
seconds later by exactly this shape, independent of how careful the correction itself was.

For a target whose **remote** content carries that marker-wrapped region, `--row <NN>`
(repeatable) is now **required** and names which row(s) this landing may touch — absent, the
landing refuses (exit 5) before any write. The committed content is then **rebased** onto the
remote: only the named rows' **lifecycle cells** (the header's Status / Verified / Reviewed
columns) come from the local file; the named rows' authoring cells, every other row, the
header, the separator, and every byte outside the markers come from the remote **unchanged**,
so a stale local copy cannot revert anything it did not name, nor a named row's title, wave or
effort. A row present in both tables but not named, whose local line differs from the
remote's, does not block the landing — it is reported and left alone: `stale-local: row <NN>
differed and was NOT written`; a named row whose local authoring cells differ is reported the
same way (`stale-local: row <NN> authoring cell(s) differed and were NOT written`).

It refuses (exit 5), never guesses, when: a named row is absent from either table (the table
changed under the caller, or there is nothing to rebase in from); either table carries a row
key more than once; a named row's line on either side has a different cell count from the
header; or a named local line carries a carriage return anywhere but its very end (it would
render as an extra row). The region is located exactly as statusgen locates it — the first
occurrence of each marker literal — and each marker must stand alone on its line; a stream
`README.md` that carries either literal but does not parse that way is **refused**, not
treated as table-less, so a drifted or mangled marker cannot silently disarm the guard.
`TestRowScopeMarkersMatchStatusgen` pins the literals to `statusgen/tree/brief.go`. A target
whose remote content carries no marker at all — or a non-README file that merely quotes them —
is not rebased: brief-path merges and `.jsonl` sidecars behave as before, and a whole-file landing
is subject to the **Removed lines** refusal above.

The guard is enforced **twice**, the same two-layer shape as the `--append-only` shrink guard
above: the pre-check builds the rebase against the fetch already in hand, and the write op
re-fetches the target **again**, independently, immediately before the commit, refusing
unless the content about to be written is exactly that fresh read with only the named rows'
lifecycle cells changed. The fresh read's content id then rides into the write as
`WriteFileInput.ExpectedSHA`: the backend refuses if its own pre-write fetch reports a
different id, and cites that id as the forge's own conditional-write precondition (GitHub's
Contents-API `sha`, GitLab's `last_commit_id`), so a table change landing after the re-check
is rejected by the forge rather than overwritten. On a forge whose default branch takes no
direct write (GitLab), the landing goes to a side branch and a draft change instead, cut from
the same content id: the fresh read's id rides into that write as `ExpectedSHA` too, so a table
change in the window between the write-time re-check and the side branch's own creation is
refused by the forge before the draft change is even opened — not left to surface later as a
merge conflict, which a side branch cut from the already-moved table would never produce.
(`cmd/deskevidence/rowscope.go`.)

## deskgit — the narrow git verb (#1555 F-1)

`cmd/deskgit` gives the desk loops the one git verb they legitimately need unprompted —
refresh refs from origin — through a binary whose own argv parser refuses everything else,
replacing the allowlist rule `Bash(git fetch *)`.

`git fetch *` was **not** read-only (#1555, F-1): the wildcard has no end anchor, so
`git fetch --upload-pack="sh -c …" <local-path>` runs that program on the local "remote"
end — unprompted arbitrary code execution, proven by execution. A glob has no `main()`;
this tool does. Same structural argument as `deskrelease`.

```bash
deskgit fetch                 # refs/remotes/origin/* only (no tags)
deskgit fetch --prune         # + drop stale remote-tracking refs (never a symbolic one)
deskgit fetch --pr <N>        # pull/<N>/head -> local branch pr<N>   (N digits only; GitLab: merge-requests/<N>/head)
deskgit fetch --branch <B>    # origin's <B> -> local branch <B>      (see --branch guards)
deskgit fetch --as <role>     # any fetch mode above, authenticated from <role>'s token file
deskgit push --as <role>      # push the CURRENT branch to origin, authenticated
```

`--branch` refuses `main`/`master` **in any case** (`Main`, `MASTER`, `mAiN`, …). Separately,
**both ref-writing modes** (`--branch` *and* `--pr`) refuse a destination that differs only by
CASE from an existing local branch — the check is keyed on the ref each mode actually writes
(`--pr N` writes `pr<N>`), not on the string the caller typed. Both matter because these modes
write into `.git/refs/heads/`, and the desk machine's filesystem (darwin/APFS) is
case-**insensitive**: `refs/heads/Main` and `refs/heads/main` are the same ref. A
case-sensitive guard was therefore a false guarantee — `--branch Main` rewrote local `main`
with an unrelated commit at exit 0, and the no-force refspec did not help because git
believed it was *creating* a ref, so no fast-forward check ran (security review blocker,
closed). The same shape was later reproduced on `--pr` — a differently-cased local `pr<N>`
replaced by an unrelated commit at exit 0 — which is why the check is keyed on the destination
ref rather than the flag. An **exact**-spelling destination on an existing branch is unaffected
and still subject to git's normal fast-forward rules.

**`--pr` asks the forge for its own ref (#5448).** GitHub serves a pull request's head at
`refs/pull/<N>/head`; GitLab serves a merge request's head at `refs/merge-requests/<iid>/head`.
The forge is resolved once from the gated origin (`ASSAY_REPO_FORGES`, then the origin host
through the well-known table), and that one answer picks both the `--pr` source ref and the
`--as` credential arm, with or without `--as`. Anything not resolved to GitLab keeps
`refs/pull/<N>/head`, so GitHub behaviour is unchanged. Either way the local branch is `pr<N>`.

**fetch runs in-process — no git child.** The old shape of this verb was a fixed `git fetch`
argv plus a stack of pins against what argv cannot close (config- and environment-supplied
programs, refspecs, submodule recursion) and an allowlisted child environment. All of that
existed because a git child honours config and environment; `deskgit fetch` now runs no child,
so there is nothing for a pin to pin. It calls `gitcore`'s go-git fetch directly:

- **Fixed refspec from validated values.** Each mode builds one Go refspec value; the only
  caller-derived values are the digits-only `<N>` and the ref-ish `<B>` (no leading `-`, no
  `+`, no `:`). Unknown flags and positional operands are refused, never ignored, and there is
  no configured refspec list for a `remote.origin.fetch` value to widen. The transport-exec
  option names `push` still needs refused (`--receive-pack`, `--exec`, `--exec-path`,
  `--upload-archive`, `--config-env`/`-c`, `-C`) are refused **by name** before the flag table
  (`transportexec.go`); `--upload-pack` is now simply an unknown flag (still exit 5).
- **No program is started for any origin shape.** An https origin uses go-git's Go HTTP
  client; an ssh origin uses its Go ssh client; a **local-path or `file://` origin** is served
  from the local repository's own storage **in-process** (`internal/gitcore/localtransport.go`
  replaces go-git's stock local transport, which would otherwise start `git-upload-pack`
  with this process's whole environment). There is no `--upload-pack` to pin, no child
  environment to scrub, no submodule recursion (go-git's fetch does not recurse) and no `PATH`
  lookup. `TestFileFetchStartsNoChild` (gitcore), `TestFetch_RunsNoGitChild` (deskgit) and
  `TestFetchFromOrigin_LocalOriginStartsNoChild` (deskmerge) put a recording `git-upload-pack`
  stand-in first on `PATH`, under environment-supplied git configuration, and fail if it ever
  runs; `TestFileProtocolIsInProcess` fails if any scheme in go-git's protocol table is served
  by a client that is not in-process.
- **What the environment still parameterises** (no program, but not nothing): the Go HTTP
  client honours the standard proxy variables (`HTTPS_PROXY`, `NO_PROXY`, …) and the system
  trust-store variables, and the ssh client reads `SSH_AUTH_SOCK`, `~/.ssh/known_hosts` and
  the host/port entries of `~/.ssh/config`. These choose a route or a trust root for a
  connection; they do not run anything.
- **Origin-URL repo gate.** The gate is the repository's own configured `remote.origin.url`,
  as go-git resolves it from the repository's config (that config's `url.<base>.insteadOf`
  rules included; global- and worktree-scope config play no part, because no git binary
  reads them) — and **the same string is the URL the fetch connects to**, so the allowed-repo
  decision and the connection cannot disagree. Exactly one url value is accepted; a
  multi-valued list is refused (exit 5). The parser rejects remote-helper (`<helper>::…`)
  forms and requires an exact `owner/repo` path for any **host-bearing** URL, so a padded URL
  cannot smuggle an allowed slug in trailing components. The repo must be in the fixed C-4
  set. (`push` still runs git and gates on `git remote get-url`; see below.)
- **The refspec is the whole write set — no tags.** No mode follows tags: a fetch writes its
  refspec's destinations and nothing else, so no `refs/tags/*` ref is created or replaced.
  (`git fetch` auto-followed tags but never replaced an existing local one; go-git's default
  tag mode writes every advertised tag whose object is present and *replaces* a differing
  local tag, so the in-process fetch sets `NoTags`.) `TestFetch_KeepsLocalTags` (deskgit) and
  `TestFetchKeepsLocalTags` (gitcore) pin it; `TestEveryFetchSetsNoTags` fails on any go-git
  fetch option literal under `tools/desk` that leaves tag-following on, with a planted
  positive control (`TestFetchTagsGuardFlagsPlant`). The same holds for `deskmerge`'s
  in-process fetch, which shares `gitcore.Fetch`.
- **gitcore, not go-git, applies the ref updates.** go-git only transfers: every refspec is
  rewritten into a forced one whose destination is a private per-call staging namespace
  (`refs/gitcore-fetch/<nonce>/…`, dropped on every path), and `gitcore` then writes each
  advertised value to its real destination under git's rules (`internal/gitcore/fetchstage.go`).
  Two go-git v5.19.2 behaviours forced this. With tags off it returns from its reference update
  *before* turning a refused non-fast-forward into an error, so `--pr`/`--branch` over an origin
  ref rewritten to a non-descendant exited 0 with the local ref still on the superseded commit;
  now that update is refused, the other destinations still land, and the fetch fails closed
  (exit 6) naming the refused ref (`TestFetch_RewrittenRefFailsClosed`,
  `TestFetchRefusesNonFastForward`). And its prune removed every unadvertised ref under the
  destination, symbolic ones included, so `--prune` deleted `refs/remotes/origin/HEAD`; now a
  symbolic ref is never pruned (`TestFetch_PruneKeepsOriginHEAD`, `TestFetchPruneKeepsSymref`)
  and never written through. As in `git fetch`, the prune runs *before* the updates and
  removes each pruned ref's reflog and the directories it empties, so when upstream replaces
  branch `X` with `X/a` (or the reverse) `--prune` clears the stale tracking ref and lands
  everything, and the git binary's own `git fetch` in that checkout still updates the new
  name (`TestFetchPruneRemovesReflog`); without `--prune` the new name is refused (exit 6,
  naming it) and every other ref still updates. A non-forced refspec never moves an existing
  tag, and one destination that cannot be written never stops the rest
  (`TestFetch_RefNameConflictMatchesGit`, which runs the git binary on an identical twin of
  each fixture, compares, then runs `git fetch` in both after a prune;
  `TestFetch_PruneScopeIsTheRefspec`). Unlike `git fetch`, the in-process fetch writes no
  reflog entry for a ref it creates or moves, and no `FETCH_HEAD`.
  `TestEveryFetchLeavesUpdatesToGitcore` fails on any go-git
  `FetchOptions`/`PullOptions` literal under `tools/desk` that is not `Force: true` or that
  sets `Prune`, with a planted positive control (`TestFetchUpdateGuardFlagsPlant`).
- **Refs are removed and written under git's own locks** (`gitcore/reflock.go`). go-git rewrites
  `packed-refs` without `packed-refs.lock`, so a branch that a concurrent `git pack-refs` packed in
  between was lost (#10457). `gitcore` takes `<ref>.lock` and `packed-refs.lock` as git does, removes
  all refs of a fetch in one rewrite, and keeps a ref whose value changed. A lock that stays held is
  never broken: the ref stays, and the fetch exits with an error that names the lock file. A process
  stopped by a signal in the few milliseconds that it holds a lock leaves the file. Delete it by
  hand once no git and no desk command runs in the repository; until then git refuses as well. A
  fetch that has nothing to remove from `packed-refs` succeeds all the same, after 5 seconds, and
  prints a warning that names the file.
- **A local origin tolerates local-only commits.** A checkout routinely holds commits its
  origin has never seen; the client offers them as "haves", and the local in-process session
  drops any have the origin cannot resolve before the server walks them — as `git
  upload-pack` does — instead of failing the fetch (`TestFetch_LocalOnlyCommitOK`,
  `TestLocalFetchWithUnpushedCommit`).
- **Branches in use are never rewritten.** `--branch`/`--pr` refuse a destination branch that
  **any** worktree of the repository — this one or a linked one — is using, as `git fetch`
  itself did: the branch its HEAD names, the branch it is in the middle of **rebasing** or
  **bisecting** (HEAD is detached meanwhile), and any branch an in-progress `rebase
  --update-refs` will rewrite. The set is read from each worktree's admin directory under the
  common directory; if it cannot be read, the fetch stops (exit 6) rather than assume none
  (`TestFetch_RefusesBusyBranch`, `TestCheckedOutBranchesInFlight`).

**Residuals on the gate — read before assuming it binds identity.** The exact-path rule
only bites on URLs the parser ROUTES to the host-bearing branch, and that routing is where
the bypasses were (security review S-1, both now closed and both covered by
`TestParseRepo_AuthorityParsing`): a `scheme://` URL whose *path* contained `@` had its real
host swallowed as userinfo, and a scp-like URL with **no** `user@` component fell through to
the lenient bare-path branch — while the same URL *with* a user was correctly refused. What
remains open:

- **Host is not bound** to `github.com` for a plain fetch — the desk's origins use ssh host
  aliases (`git@github-example:owner/repo`), so an exact allowed `owner/repo` on an unexpected
  host still passes and does a read-only, unauthenticated fetch; host-allowlist binding is a
  follow-up. (`--as` binds the credential to `github.com`; see below.)
- **Bare local paths are gated by the local-roots allowlist** (#215, formerly a
  residual). A real local repo lives at an arbitrary absolute path, so no `owner/repo` shape
  applies — but the parser no longer reads its identity off the last two path components
  either. `deskkit.RepoForLocalPath` resolves the path to its **canonical absolute form**
  (symlinks included) and admits it only when it **is** a configured local root
  (`DESK_ROOTS` / topology) — by equality, not descendant containment, so a bare repo planted
  at `<root>/vendor/x.git` cannot inherit the root's identity — taking the repo from the
  **root**, not the path. A root that resolves to the **process working directory** (the
  compiled `.` home root when `DESK_ROOTS` is unset) is skipped: a root meaning "wherever I
  run" cannot anchor identity. `file://` URLs route through the **same** gate, since they too
  name a purely local path. So an `insteadOf` rewrite to a directory merely *named* to spell
  an allowed slug is refused with no lenient fallback.
- **The audit line is not a second gate**, but it is not blind. C-5 remains a ledger of what
  the gate *allowed* — it refuses nothing. It records the **origin URL** alongside the parsed
  slug on the success path (security review Q6), with any userinfo redacted so the ledger
  never becomes a credential store.

It is **not a sandbox**. `cmdFetch` binds to `os.Getwd()` and does not check the worktree
against deskkit's known roots, so the **caller chooses the repo** and with it the
`.git/config` that names origin. What the fetch can no longer be made to do through that
config or the environment is **run a program** — the class the old pins and scrub chased key
by key — because the in-process fetch reads no program-naming key and starts no process.
What the config still decides is the origin URL, and that is exactly what the gate above
checks.

For **push**, `deskgit` checks the ownership and permissions of `/usr/bin/git`
and its ancestors before launch. It uses the absolute executable with a fixed
`/usr/bin:/bin` search path for Git's children, a fixed argument list and the
`--receive-pack` and `--no-recurse-submodules` settings. Maintenance uses the
same Git executable and search path for hook inventory and updates.

### Authenticated transport — `--as <role>` (fetch and push)

**Repository selection.** Run `deskgit` from the repository whose origin is being
checked. It accepts neither git's `-C` option nor a repository operand. For a
worker reading a configured board root, use
`(cd "$root" && deskgit fetch --as worker) && fanoutloop plan --root "$root"`,
where `root` is the inventory's absolute path. Directory selection and fetch must
succeed before planning; the subshell preserves the caller's working directory.

`--as <role>` supplies a role's App installation token to git from the 0600 token file the
role already owns, and is the **sanctioned replacement for the inline credential-helper
recipe** the desk roles used to retype before every push and private-remote refresh (the
shell-function helper that reads the token file, needed because the shared checkout's ambient
helper shadows per-worktree config and a token-in-URL is refused by policy). It puts that
token path behind the same fixed-argv guard the rest of `deskgit` enforces. `deskgit fetch`
(no `--as`) is unchanged: no identity check, no credential path.

**What the token never touches.** It is READ from the role's token file. For **fetch** it is
then handed to the in-process transport as an in-memory Go value (HTTP basic auth,
`x-access-token` as the username) — no file, no environment variable, no helper, no child.
For **push** it is PASSED to the one child git process through exactly one environment
variable (`DESKGIT_TOKEN`) and an ephemeral credential-helper script (`x-access-token` as the
username; `$DESKGIT_TOKEN` as the password), in a private `0700` temp dir removed on **every**
return path including error. Either way the token is **never** placed in argv, in a URL, in
stdout/stderr, or in the audit line. The push argv carries `-c credential.helper=` **before
the verb**, which clears the helper list on the command line so **no ambient or configured
credential helper is ever consulted**, then adds the ephemeral helper under the host-scoped
key `credential.https://github.com.helper` — see the answer-point binding below. No
`GIT_ASKPASS` is set.

**Identity binding.** `--as <role>` MUST equal the App role this session's loop identity
binds (`$DESK_LOOP` → `deskkit.SessionTokenRole`); a mismatch is exit 5 **before any token is
read**, so a session cannot borrow another role's token by naming it. The token is minted per
**owner** of the effective origin slug (never a caller `--repo`), so it authenticates only the
repository the effective-URL gate already admitted.

**Host binding — github.com only, in two layers.** The helper answers the GitHub App-token
username, so this transport speaks only GitHub.

*Layer 1, the origin destinations.* Before any token is minted or read, `--as` checks every
origin URL the verb will use. For push it asks git itself (`git remote get-url --push --all
origin`, a config read that contacts nothing): every `remote.origin.pushurl` value, or with none
every `url` value, with `insteadOf` and `pushInsteadOf` rewrites from every config scope (global
and worktree included) applied. For fetch it is the single origin URL the gate above decided on
— the one the fetch connects to. Each URL must name the
origin repo, have a host of exactly `github.com` (no lookalike, subdomain, trailing dot,
userinfo trick or self-hosted instance), and not be cleartext `http://`. If any URL fails, the
verb is refused (exit 5) and nothing is minted. A repo the roster maps to another forge
(`ASSAY_REPO_FORGES`) is refused the same way for push. A **local-path origin is refused** under `--as`:
it has no host to bind a GitHub token to. Plain `deskgit fetch` (no `--as`) is unaffected.

**`fetch --as` on a GitLab-served repo (#5028).** When the forge map (`ASSAY_REPO_FORGES`, then
the origin host through the well-known table) resolves the repo to GitLab, `fetch --as <role>`
takes the GitLab arm instead of refusing: `deskkit.CheckoutGitRead` checks the session role,
requires exactly one plain `https` origin on the configured instance's host and port
(`GITLAB_API_BASE`; unset is exit 6, never a gitlab.com default), and reads the role's
provisioned GitLab custody token through `deskkit.ResolveRoleCredential` (never minted). The
token rides the in-memory hand-off as `oauth2` basic auth, to the gated origin URL only. A
forge nothing resolves stays on the GitHub arm and is refused (exit 5) unless its origin is on
github.com. GitHub behaviour is unchanged. `push --as` still speaks only GitHub. The identity
binding above holds on the GitLab arm too, and is checked again inside `CheckoutGitRead`: `--as`
must equal the role `$DESK_LOOP` binds, so a cross-role `--as` exits 5 before any custody file
is read.

*Layer 2, the answer point.* The credential is bound where it is answered, not only where
destinations are listed. For **fetch** that is the in-memory hand-off itself: the token is
attached only when the URL being fetched is `https` with a host of exactly `github.com`
(default port or `:443`); any other URL is fetched with no credential. For **push**, git can
talk to hosts that are on no origin list during the verb — a recursed submodule's own remote,
an `http.proxy` whose URL names a user and asks the credential machinery for its password, or a
destination config rewritten after layer 1 read it — so git asks the host-scoped helper only
about `https://github.com`, and the helper itself also answers only a request for
`protocol=https`, `host=github.com` (or `github.com:443`). Any other prompt goes unanswered and,
with terminal prompts disabled, fails closed. `push` also pins
`--no-recurse-submodules`, so push recursion configured in any scope never pushes
a submodule to its own remote.

**`deskgit push --as <role>`** pushes the **current branch** to origin over that authenticated
transport, with a FIXED argv and nothing appendable:

```
git -c credential.helper= -c credential.https://github.com.helper=!'<ephemeral helper>' \
    push --porcelain --receive-pack=git-receive-pack --no-recurse-submodules origin refs/heads/<B>:refs/heads/<B>
```

- `<B>` is the current branch (`symbolic-ref --short HEAD`), validated by the **same** rule
  `fetch --branch` uses and **never `main`/`master` in any case**; a **detached HEAD** has no
  branch to push and is refused (exit 5).
- `--receive-pack=git-receive-pack` is pinned, overriding any config/env receive-pack.
- `--no-recurse-submodules` is pinned, overriding `push.recurseSubmodules` /
  `submodule.recurse` from any config scope.
- `--porcelain` makes git report each ref's outcome. A push that moved no ref (git's
  "Everything up-to-date", which still exits 0) is logged `noop`, so it never renews the
  HEARTBEAT lease.
- `--force`/`--force-with-lease`, `--delete`, `--prune`, `--mirror`, `--tags` and `--no-verify`
  are refused **by name, with their own reason, before the FlagSet** (`checkPushSafety`); a
  caller `--receive-pack` is refused by the transport-exec guard. None of them is in the
  constructed argv, so none can be reached by any spelling.
- push gates on its origin URL as git resolves it (`git remote get-url --all origin`, one value
  only, the same parser and C-4 set as fetch), then on every push destination (the host
  binding above), is charged to the
  **outward-write budget** (`deskkit.AllowWrite`, unlike fetch), and its **pre-push hook**
  (`deskpushguard`, via `core.hooksPath`) still runs — no `--no-verify` is ever passed.

`deskpr`'s own push is deliberately **not** routed through this verb yet; that is a follow-up
once `push --as` is verified.

Plain `deskgit fetch` (no `--as`) is a **local-read verb**: network read-only, no outward
write, no credentials, so — like `deskwt` — it takes the audit line (C-5) and kill switch
(C-6) but NOT the rate limit. `push --as` and `fetch --as` add the credential channel above;
`push` additionally takes the outward-write budget.
Exit: `0` ok · `3` disabled · `5` refused · `6` unverifiable.

**The allowlist half lives in the consuming repo**, not here — this repo ships the binary.
A repo adopting `deskgit` removes `Bash(git fetch *)` from its own `.claude/settings.json`
and allows the **fully anchored** `/opt/desk-tools/bin/deskgit fetch` / `… --prune` (no
trailing `*`, so nothing is appendable). The `--pr`/`--branch` modes carry a value that
would need a trailing `*`, so they are deliberately NOT allowlisted and prompt. The `go run`
form must be excluded: it would compile and run agent-writable source, which is the same
unprompted-code-execution class this tool exists to remove. Until `sudo make desk-install`,
`deskgit fetch` prompts (fail-safe). For the first such adoption, see #1556.

## writeguard — the F-34 isolation backstop (PreToolUse hook)

`cmd/writeguard` is the Claude Code PreToolUse hook (registered in `.claude/settings.json`)
that mechanically refuses writes to the SHARED checkout: Edit/Write/MultiEdit/NotebookEdit
targets inside it, and recognized Bash commands that write into it or cd into it.
Decisions come from `deskcore/writepolicy`; the command observes paths, Git, claims
and callouts and renders the existing hook protocol. See [the contract](../../docs/write-policy.md)
and [source/consumer qualification](../../docs/write-policy-consumers.md). Legacy
parse/Git failures produce no decision; that mapping is not available to managed admission.

**Deployment.** The supported harness configuration invokes the installed writeguard
binary for file-edit tools and Bash. This public source tree has no adopter
`.claude/settings.json`; `TestSettingsJSONWiresWriteguard` therefore skips. Building
or publishing this package does not install or arm a hook. An adopter must separately
qualify its actual configuration, missing-binary behavior and sandbox boundaries.

**The shared-homed exemption is OPT-IN (#1035).** A session homed in the shared checkout
(project dir AND payload cwd both resolve there, per #1007) is exempt ONLY when the
exemption is explicitly CLAIMED, in one of two ways:

```bash
export WRITEGUARD_SHARED_OK=1                       # direct human shell, once per shell
# or, in a HUMAN TERMINAL (outside Claude Code — see below):
mkdir -p ~/.config/assay
printf '%s\n' /path/to/shared-checkout > ~/.config/assay/writeguard-shared-ok
```

This mirrors the `.githooks/pre-commit` `ASSAY_MAIN_COMMIT_OK` main-commit gate. Without a
claim, a shared-homed session's writes to the shared checkout are BLOCKED with a message
naming both mechanisms and the isolation alternative — because sanctioned boot
instructions ("cd into the checkout so the skill resolves") create dispatched sessions
that are shared-homed by construction (the #1035 billy incident). The claim never widens
anything else: a worktree-homed session that inherits it stays fully guarded.
Dispatched/worker sessions must NOT claim it — isolate instead
(`git worktree add ../tracker-<name> -b <branch> origin/main`, absolute sibling path).

**Why the sentinel file exists (#1190).** The env var alone made the sanctioned exemption
UNREACHABLE from the Claude Code Bash tool: every Bash call runs a fresh shell, and the
hook reads its own process env, so an inline `WRITEGUARD_SHARED_OK=1 cmd` prefix can never
be seen by the guard. The file survives the per-call shell — and, so it cannot quietly
become a permanent machine-wide exemption, it **expires** (12h from mtime by default,
`WRITEGUARD_SHARED_OK_TTL`; renew by touching it again, drop it with `rm`) and can be
**scoped** by writing shared-checkout paths into it, one per line (an empty file claims any
checkout). `WRITEGUARD_SHARED_OK_FILE` overrides the path; `XDG_CONFIG_HOME` is honored.

The installed hook policy at `/opt/desk-tools/etc/hooks.yaml` is human-only.
A checkout claim never permits a session to change it.

**The claim is HUMAN-ONLY, mechanically (#1259 review).** The guard REFUSES every
tool-surface write to the sentinel path — Bash and Edit/Write/MultiEdit/NotebookEdit
alike, from every session, before the exemption gate, so an exempt session cannot renew
its own claim either. Make the claim (or renew or drop it) in your own terminal, outside
Claude Code, where no hook runs.

The reason is that a file, unlike the env var, is settable by exactly the population the
gate exists to exclude: a dispatched worker can `touch` it as easily as a human can, and
dispatched workers are shared-homed by construction (#1035) — one Bash call and every
shared-homed session on the machine was exempt for 12h, with the block message supplying
the recipe. `WRITEGUARD_SHARED_OK` was un-settable from a session not by policy but by
construction (the hook reads its own process env); refusing writes to the sentinel path
restores that property for the file. What distinguishes a human act from an agent act
here is not intent, which the guard cannot read, but the tool surface: agents write
through hooks, humans at a terminal do not.

This is a hook-level control, not a sandbox. Like every other rule in the guard it keys on
the command string, so an agent that writes a helper script and runs it, or reaches the
filesystem from an interpreter (`python3 -c`, `perl -i`), is not stopped — the same limit
the whole guard has. It removes the one-token reflex path, which is the failure mode that
was observed.

**A write indicator means a WRITE (#1190).** The guard blocks on what a command WRITES,
never on a keyword appearing in it:

- Indicator regexes run against the command with **literal text masked** — quoted spans
  and heredoc bodies. `awk 'NF>1 {print $1}'` is not a redirect, a `--body '> quoted'` is
  a markdown blockquote, and an issue body naming `statusgen` runs nothing. Text that is
  itself a command stays visible: the argument of `sh -c` / `eval`, a heredoc fed to a
  shell, and a quoted command NAME (`"rm" -rf x`), so `sh -c 'rm <shared>/x'` still blocks.
  A `<<WORD` inside a comment or a quoted string does not introduce a heredoc.
- The tool indicators require an **invocation**: `<worktree>/tools/statusgen/registers.go`
  mentions the name mid-path, `grep -rn statusgen x` runs grep. Wrappers keep the tool in
  command position (`timeout 60 statusgen`, `xargs statusgen`, `sh -c 'statusgen'`).
  Read-only board modes (`--lint`, `--check`, `--dry-run`) write nothing and never block —
  but only within the invocation's own segment, so a `--lint` on a later line cannot
  disarm an earlier real run.
- Git's mutating subcommands must END AT A SHELL BOUNDARY: `git merge-base` is not
  `git merge`. Read-only modes of mutating subcommands (`stash list`, `clean -n`,
  `apply --check`, any `--help`) write nothing.
- Relative targets resolve against the **effective cwd** — the payload cwd, advanced ONLY
  along a leading `&&`-chain of literal `cd`s (`cd /abs/worktree && …`, the shape a
  dispatched worker whose Bash cwd resets to the payload cwd actually writes). `&&` is
  what makes that sound: if the cd fails, nothing after it runs. Every other cwd-changing
  construct — a `;`- or newline-separated `cd`, a subshell or `sh -c` cd, `pushd`/`popd`,
  a target the guard cannot resolve — leaves the frame at the payload cwd, fail-safe.
  (A `cd` INTO the shared checkout is blocked outright, so the frame only moves out.)
- That `cd`-into-shared detection reads the **literal-masked** command too, on the same
  rule as the indicators: a `cd` quoted in prose or a heredoc body is not a `cd`, so
  `grep -n 'cd ..' f.go` and `gh issue create --body "run: cd docs && ls"` write nothing
  and pass, while `sh -c 'cd <shared> && …'` and `bash <<EOF … cd <shared> …` — text that
  IS a command — stay visible and still block.
- A **`$( … )` substitution inside double quotes stays visible**, on that same "text that IS
  a command" rule: the shell executes it before the surrounding command runs, so
  `echo "$(cd <shared> && rm -rf docs)"` really does delete the directory. Its own quoting
  cannot end the span early (a `)` inside `'…'` is a literal), nesting is counted, and `\$(`
  is prose. Single quotes need no equivalent — no substitution happens inside them.
  **Deliberately not mirrored in the cwd-frame masking**: `$( … )` runs in a subshell, so a
  `cd` inside it must stay hidden or `echo "$(cd /tmp)" && rm -rf docs` would move the frame
  and fail open.
- The **heredoc delimiter's quoting** decides the same thing for a heredoc body. An
  UNQUOTED word (`<<EOF`) makes the shell expand the body before the introducing command
  ever runs, so `cat <<EOF … $(rm -rf <shared>/docs) … EOF` genuinely deletes — `cat` never
  sees it, and `gh pr comment --body-file - <<EOF` is a daily desk shape. `$( … )` spans in
  such a body therefore stay visible, with the same depth counting, inner-quote handling and
  `\$(` escape as above. A QUOTED word (`<<'EOF'` / `<<"EOF"`) suppresses expansion
  entirely, so its body is literal text and is masked as prose. Blank/keep are computed for
  ALL heredocs before any byte is written, so two heredocs on one line — which share a body
  offset — cannot un-preserve each other's executed code in either delimiter order.
- **Expansion means all expansion**: `` ` … ` `` is kept visible wherever `$( … )` is, i.e.
  in an unquoted heredoc body and inside double quotes. The backtick is the markdown
  code-span character, so `gh pr comment --body-file - <<EOF` carrying one is ordinary desk
  text that bash runs. A quoted delimiter and single quotes suppress it, and `` \` `` is
  prose, so markdown recipes written the normal way still pass.
- **The masker fails CLOSED, because the write detector reads its output.** Indicator
  scanning runs over `maskLiterals`, so anything wrongly blanked is an admit. Spans open and
  close on the shell's rules — an escaped `\'` opens nothing, `\"` inside double quotes
  closes nothing, and a quote inside a `#` comment is not a quote — and an UNTERMINATED span
  is restored verbatim rather than blanked. A comment's text is still masked (it executes
  nothing); only its effect on quote state is removed. Rule of thumb: masking may blank only
  what it positively understands.
- A path whose head is a shell expansion is **resolved where the command says what it is**:
  `$HOME`, `$(pwd)`/`` `pwd` ``, a literal `NAME=value` bound earlier in the same command
  (`D=<shared>; rm -rf $D/dist` blocks), or an exported variable in the hook's environment.
  Shell-dynamic variables (`$OLDPWD`, `$RANDOM`, …) are never read from that environment.
  A head that survives all of it is unknown and is judged against the frame, exactly as
  before — so it blocks from a frame inside the shared checkout and passes from outside.
  A literal shared prefix is always evidence: `<shared>/$SUB` blocks.
- **Copy-like commands** (`cp`, `rsync`, `install`, `ln`) write only their destination;
  their sources are reads — unless a flag makes the source a write too
  (`rsync --remove-source-files`). `mv`/`rm` mutate every argument, so those are unchanged.

**Known-uncovered** (true before this PR and unchanged by it; not regressions): escaped or
split command names (`\rm`, `r"m"`, `'git' clean`), interpreters (`python3 -c`,
`perl -i -pe`), `rsync --backup-dir`, and the git mutations not in the
alternation (`revert`, `pull`, `branch -f`, `worktree add`, `config`).

`find` mutation forms already recognized by the existing classifier are covered by
`TestIssue1193FindDeleteExec` (18 cases). This does not qualify arbitrary `find` commands.

Backtick substitution was listed here as uncovered-and-unchanged. **That was wrong and is
measured wrong** (#1259 security review S-3): this PR's masking is what hid it, so main
refused shapes an intermediate head admitted, verified by canary. Backticks are now handled
wherever the shell expands them, and `#1330` covers only what remains — a backtick payload
in a context nothing expands.

Also uncovered, and a **deliberate trade** made by masking the `cd` scan: writing a script
whose body contains a `cd` into the checkout and running it in the SAME call —
`cat > f <<'EOF' … cd <shared> … EOF` then `bash f`. The heredoc introducer is `cat`, not a
shell, so the body is prose to the guard. Splitting the write and the run across two tool
calls defeats every version of this guard including the pre-PR one, so the masking is not
what makes this reachable; it is the price of not blocking every issue body that quotes a
shell recipe.

**Known-over-covered** (a write the guard refuses even though it lands outside the
checkout): a target whose head is a command substitution the guard cannot evaluate —
`T=$(mktemp -d); echo x > $T/f` — is judged against the frame, so it blocks from a cwd
inside the shared checkout. `$(mktemp -d)` is a common agent idiom, so expect to meet
this; it is the fail-safe working as designed, not a regression (main behaves the same),
and the fix is to name the destination literally or `cd` there along an `&&`-chain first.

The shape you are most likely to meet first is a **`;`-separated `cd`**:
`cd <temporary-root> && … ; cd <worktree> && git fetch … && git checkout …`. The `;` makes
the second `cd` non-honorable, so the frame stays at the payload cwd — and if that cwd is
the shared checkout, the `git fetch`/`git checkout` read as targeting it and block. Correct
and unchanged by this PR: only an `&&`-chain guarantees the `cd` actually succeeded. Chain
with `&&` throughout, or pass `git -C <dir>`.

## muhar — the mutation harness that proves each mutation landed (#34)

`cmd/muhar` is a mutation-testing harness with a **proven-landed guarantee**. Mutation
testing — break the thing a check guards, confirm the check screams — is the load-bearing
habit of the review system, but a harness that silently fails to mutate reports "the gate
does not fire" for a gate it never actually broke, and a **false NOT-CAUGHT is
indistinguishable from a real one** (#34: a reviewer's ad-hoc `sed -i ''`
no-op'd under GNU sed, ran the suite against pristine source, and reported every guard in
the PR as untested). `muhar` makes that impossible by construction:

1. **A mutation is not applied until it is proven applied.** `applyEdit` hard-fails on a
   no-op edit (target text absent, `old == new`, or content unchanged), and `runOne`
   **re-reads the file from disk after writing** to confirm the intended bytes landed. No
   proof, no result.
2. **Three states, never two:** `CAUGHT` (checked-failed) / `NOT_CAUGHT` (checked-clean) /
   `COULD_NOT_MUTATE` (could-not-check). A failed edit is its own state — it never
   collapses into `NOT_CAUGHT`.
3. **A mandatory positive control** — a mutation the suite MUST catch (a structural
   invariant). If the control is not caught, the harness is broken and the **entire run is
   discarded**, not reported as a clean gate. A harness with no failing control is a green
   light with no bulb.
4. **A baseline run on pristine source must be green**, or the run is discarded (a red
   baseline makes every "caught" meaningless).

```bash
muhar -spec mutations.json               # exit 0 = every mutation caught; exit 3 = healthy run, but not all caught (see stdout); exit 2 = HARNESS BROKEN, discard
muhar -spec mutations.json -j 0          # same verdicts, one worker per CPU
muhar -spec mutations.json -shard 1/3    # this invocation's third of the spec (0-based i of n)
```

The spec is JSON: `{root, test, control, mutations[]}` where `test` is the suite command
(non-zero exit == mutation caught) and `control` is the always-caught mutation. A broken
run prints only `HARNESS BROKEN` and its reason — never per-guard verdicts, because those
are the very thing that cannot be trusted.

**`-j`, and why a parallel sweep does not lie.** A sweep is one full suite run per
mutation, run end to end, so a 24-mutation gate costs 26 suite runs of wall time (baseline
+ control + 24) for work that is entirely independent. `-j N` puts N mutations in flight at
once; `-j 0` sizes the pool to the machine's CPU count; the default `1` is the historical
sequential, in-place sweep. The one thing that would make a parallel sweep untrustworthy is
two workers editing the same file, so **each worker owns an isolated copy of the spec's
root** and mutates only that. Three properties keep the verdicts identical to a sequential
run: the baseline and the positive control still run first, in a workspace, and still gate
the whole run before any mutation is dealt out; results are indexed by **spec position**, so
the report does not depend on which worker finished first; and a workspace that cannot be
provisioned is a `HARNESS BROKEN` run, never a quiet fallback to a shared tree. `-j` moves
the wall time and nothing else — the per-guard verdicts, their order, and the totals line
CI gates on are unchanged.

**`-shard i/n`, and why a sharded sweep still covers the spec.** `-j` parallelises within
one machine; `-shard` splits one spec across **n separate invocations** (CI matrix legs on
separate runners). Shard `i` (0-based, `0 <= i < n`) runs only the mutations at spec index
≡ i (mod n) — round-robin, so for a fixed `n` the shards are **pairwise disjoint and their
union is exactly the spec**: across all n invocations every mutation runs exactly once
(`TestShardSelectPartitions` proves disjointness + completeness + order for a range of
sizes and shard counts). The baseline and the positive control are **not** sharded — every
shard re-runs both in full, so each invocation is independently trustworthy and a broken
harness reddens every leg. The selection is echoed to stderr (`shard i/n — running k of M
mutations`) so a shard's partial report is never mistaken for a complete sweep; the caller
owns running all n shards. A malformed `-shard` (index out of range, zero shards,
non-integers) is a refusal, never a silent fall-back to the full or empty set.

**Mutant schemata: one build per worker, for a spec that opts in (#2635).** Most of a
classic mutant's cost is compiling and vetting the mutated package, not running its tests.
A spec that sets `"schemata": true` (and whose `test` is a `go test … -count=1` command)
has every eligible mutant compiled into **one** build per worker: a `-overlay` tree (the
real files are never touched) in which each mutated function starts with `if <selector> ==
"<id>" { <mutated body> }`, the selector read from `MUHAR_SCHEMATA_MUTANT`, and `//line`
directives keep every file, line and function name what the classic mutated file would
report. A mutant then costs a link and a test run. A mutant is eligible only when its edit
sits inside one function body of a writable file and leaves the declarations alone (no
labels, no `:=` redeclaring a parameter or result); mutants that do not compile together
are found by one `go build -gcflags=-e` probe and dropped; the schemata baseline (no mutant
selected) must be green in every worker copy, and an eligible positive control must be
CAUGHT through it, or that run (or worker) is classic. A schemata NOT CAUGHT is re-run the
classic way, so every NOT CAUGHT on the report is a classic verdict.

Schemata is **off unless the spec asks for it**, because it rests on one assumption about
the suite: that no test cross-checks two views of the code. Under schemata the mutant is
live only in processes that inherit the selector and build through the overlay; the file on
disk stays pristine. A test that compares the running code with its own source file, or
with a child process started with a scrubbed environment, can go red because the two views
disagree, and that red would be reported CAUGHT for a mutant the classic run calls NOT
CAUGHT (`TestSchemataIsOptIn` pins the classic verdict for exactly that suite). Tests that
depend on closure names, inlining or allocation counts can do the same. Turn it on for a
spec only after a classic-vs-schemata run of that spec gives identical reports, and re-check
when the suite gains such a test. `internal/deskkit/mutations.json` is the one spec opted in
(parity recorded on #2653). Everything else — the baseline, the control, ineligible mutants,
`-shard`, `-j` — runs as before, the report on stdout keeps its shape, and schemata notes
go to stderr.

`muhar` does **not** call `deskkit.Guard()`: it is a local diagnostic that makes no
outward writes (no GitHub, no shared-state mutation — it edits a source file and restores
it in the same run), so the C-6 kill switch and outward-write rate limit do not apply, the
same documented exemption class as `writeguard`. Halting local mutation testing serves no
safety purpose.


## desksourceguard — the source pin is a commit, not a tag (#519)

A consumer of desk-tools pins two things. The **binaries** are tag + sha256, and that half
has always been safe: a digest committed in `.assay-versions` is something a re-tagged
release cannot silently substitute. The **source** — the `tools/desk` tree a consumer
materialises so it can run the `//go:build consumer` structural tests — was pinned by **tag
alone**. A release tag is a mutable ref, so the tree a consumer's own `gate-pins` job
compiled could be changed *after* the pin was reviewed, by repointing the tag, with the
consumer's diff unchanged and nothing to show for it. Reproduced with a real git origin: the
same consumer tree, the same `.assay-versions`, two clones, two different compiled trees.

`cmd/desksourceguard` closes it by moving the anchor from the tag to the **commit**, which is
content-addressed and cannot be re-resolved:

```bash
desksourceguard --source "$RUNNER_TEMP/assay-src" --repo-root .
```

Three agreements, all fail-closed (`5` refused / `6` unverifiable — nothing collapses to 0):

1. **One release.** `desk-tools-source` and `desk-tools-<platform>` name the same tag, so the
   two halves of the pin cannot drift into naming different releases.
2. **The compiled tree is the pinned commit.** `git rev-parse HEAD` of the materialised
   checkout equals the pinned 40-hex SHA. A repointed tag goes RED here; the refusal names
   both commits so an operator can tell a repoint from a stale pin.
3. **The pinned commit is the binaries' commit.** The pin must have this binary's `SourceSHA`
   stamp as a prefix. That stamp arrived inside a tarball whose sha256 the consumer already
   verified against `.assay-versions`, so it is **hash-anchored** — it is what ties the source
   pin to the binary pin. Without it a consumer could pin a source commit unrelated to the
   binaries it runs and (1) and (2) would both still pass.

Two ordering choices are load-bearing. The guard is a **binary**, not a script in the cloned
tree: it runs before a line of that tree is compiled, and a check living in the tree could be
edited by the same repoint it exists to catch. And the consumer **clones the tag and then
verifies**, rather than fetching the pinned SHA directly — fetching by SHA would quietly use
the right tree and never report that a release tag had moved.

An unstamped build (`go run`, or `go build` without the release `-ldflags`) is refused
outright rather than warned about: agreement (3) is the whole anchor, and an unstamped binary
has nothing to anchor to.

`cmd/desksourceguard/mutations.json` is the `muhar` spec for its refusals — eight mutations,
each deleting or inverting exactly one refusal, all of which must redden the suite. It runs
in CI (`.github/workflows/tools.yml`), not only on request: a guard whose refusals can be
deleted with the suite still green is not a guard.

`desksourceguard` does **not** call `deskkit.Guard()`: it runs in GitHub Actions, not in a
desk session, and a desk kill switch must not decide whether a supply-chain check runs.

### Consumer wiring

The guard ships in the tarball, so a consumer gets it with the next pin bump — and by the
pin-file rule "a pin bump travels in the same commit as whatever depends on it"
(`docs/distribution.md` rule 5), that bump is where the wiring belongs. Two edits.

`.assay-versions` gains the source pin, harvested from the tag being pinned:

```bash
git ls-remote origin "refs/tags/desk-tools/vX.Y.Z^{}"   # the COMMIT, not the tag object
```

```
desk-tools-source       desk-tools/vX.Y.Z <40-hex-commit>  # the commit the binaries were built from
```

and the source-materialising step verifies before it hands the tree over — after the clone,
before anything compiles:

```bash
git clone --depth 1 --branch "$tag" --filter=blob:none --sparse "$repo_url" "$src"
git -C "$src" sparse-checkout set tools/desk
desksourceguard --source "$src" --repo-root .     # exits 5/6 rather than compile an unreviewed tree
mv "$src/tools/desk" "$GITHUB_WORKSPACE/tools/desk"
```


## deskrelease — the guarded release-tag cutter (#1538)

`cmd/deskrelease` creates a release tag — `desk-tools/vX.Y.Z` or `statusgen/vX.Y.Z` — as
the **desk App**, via the GitHub **git-data API**. It exists so that cutting a release
does not require granting an agent the `git push` verb.

**Why a binary rather than an allow-list rule.** Claude Code's Bash wildcard "matches any
sequence of characters **including spaces**", so one `*` spans arguments and a glob has no
end-of-command anchor. `Bash(git push origin desk-tools/v*)` therefore also matched
`git push origin desk-tools/v0.1.1 +HEAD:refs/heads/main`. Four escapes were confirmed
against a throwaway bare repo (#1538): `^{}:refs/heads/main` moved a branch, a bare
` +main` force-moved one with no `-f`, bundled `-uf` forced past all four `--force` deny
rules, and ` :refs/heads/<branch>` deleted a non-default branch. Nothing downstream caught
them — branch protection is unavailable on this plan (HTTP 403), F-13 is a pre-**commit**
hook so a refspec write to `main` never reaches it, and `deskpushguard` neither inspects
destination refs nor fails closed. The allow-list was the only layer.

Deny-rule patches were evaluated and rejected as the durable answer: the first candidate
set blocked 8 of 23 dangerous shapes, was quote-defeatable (`<tag> "+main"` evades
`* +*`), and a rule ending `:*` parses as a legacy **prefix** rule, so the obvious
`Bash(git push *:*)` is inert. See #1555 — 27 of 29 allow rules end in unanchored
wildcards; this is one instance of a general gap.

`Bash(/opt/desk-tools/bin/deskrelease cut *)` has the same trailing-wildcard shape, but
the **last** layer that wildcard reaches is **this binary's argv parser**, which refuses
everything it does not recognise. Two precisions, since the whole argument here is that
absolute-sounding claims about matchers are what produced #1538:

- The wildcard does **not** reach only this parser — the **shell** sees the command text
  first, and this binary cannot improve that layer. What it supplies is the **end anchor**
  the glob was missing: whatever argv survives the shell arrives somewhere that refuses
  anything unrecognised, rather than at `git push`, which does not.
- The rule must name the **absolute path**. `/opt/desk-tools/bin` is **not on `PATH`** —
  every desk tool is invoked as `/opt/desk-tools/bin/<tool> …` — so `Bash(deskrelease cut *)`
  could never match the command text and would be an **inert rule**, the same dead-rule
  defect described above for `git -C … push` against `^git push origin …`. Putting the bare
  name on `PATH` to make it match is worse: the grant would then authorise whatever
  `deskrelease` resolves to, including a `tools/desk/dist/deskrelease` built from any
  branch — the same argument `deskkit.OwnProgram` makes one level down.

**What it does, and nothing else (C-7):**

| | |
|---|---|
| verbs | `cut <tag>` only. No delete, force, move, override, or waiver verb exists. |
| tag validation | two independent layers: a refspec-metacharacter screen (`:` `+` `^` `~` `@` `*` `?` `[` `\`, whitespace, control chars) and the anchored pattern `^(desk-tools\|statusgen)/v[0-9]+\.[0-9]+\.[0-9]+$`. Each refuses with its own reason. |
| argv | **exactly** `<tag>` (+ optional `--dry-run`). Any extra operand or unknown flag is REFUSED (exit 5, audited), never ignored. That includes a help word after the tag or beside any other word, and a flag written before `cut`. The help word ALONE (`cut -h`, `cut --help`) is the verb's help, like `deskrelease help cut`: exit 0, answered before any config read, lock or audit write. `cut` takes its argv raw from the command tree, so this parser is the only one that reads it. |
| input | argv only — never stdin, never an environment variable. |
| `--dry-run` | validates, reads the remote, and stops **before** `POST /git/refs`. **When the tag is still free** — the case the flag is for — exit 0, audited `result=dryrun` — a class **neither rate-limit meter counts** (#214). It used to audit `noop`, which the non-progress breaker counts, so five rehearsals opened a 15-minute breaker against the real cut: checking whether a release was safe could lock the release out. A dry run is still *subject* to both meters; it just does not feed them, and it is IGNORED rather than treated as progress, so it cannot reset a breaker a real refusal loop opened either. Against a tag that already **exists**, the stop is never reached: the row below settles the invocation first, and the rehearsal audits `noop`/`refused`/`unverifiable` like the real thing. |
| transport | `POST /repos/{owner}/{repo}/git/refs`. `git push` is never executed; no local checkout is touched, so a `git -C` variance and a stale sibling clone are both impossible. |
| release point | re-read at act time from `GET …/git/ref/heads/main`. There is no `--sha` — a caller cannot choose the commit that gets released. |
| existing tag | Never moved or re-pointed. Consumers pin tag+sha256, so a moved tag is the substitution the pin prevents. `POST /git/refs` is itself create-only (422), so this holds at the transport too. An existing **lightweight** tag already at the current `main` HEAD is a NOOP (exit 0, nothing written) so a transient error cannot burn a version; at any other commit — or when `main` cannot be resolved — it is REFUSED. That discrimination needs the ref to point at a **commit**: an **annotated** tag (every tag the `workflow_dispatch` path cuts) is UNVERIFIABLE (exit 6, nothing written) before either outcome is reached — see "One interaction to know about" below. Fix forward with the next patch version. |
| tag object | **LIGHTWEIGHT** — a ref, not a tag object. Consequences below. |
| repo | compiled in (`medici-finance/assay`); no `--repo` flag exists. |
| identity | `desktoken desk --repo …` — releases carry a named App, not a session's ambient credential. |

It leaves `release-desk.yml`, `release-statusgen.yml` and `releaseguard` untouched: the
tag ref still fires `on: push: tags:`, and the unwaivable `on-main` / `tag-format` checks
still gate the build (empirically confirmed — an API-created tag produced a real release
with 4 assets).

### The tag is lightweight — and that closes the waiver channel

`POST /git/refs` creates a **ref**, not a tag object: `desk-tools/v0.1.2`, cut this way,
reports `object.type = commit` where an annotated tag would report `tag`. There is
therefore **no tag message**, and nobody composes one.

That is deliberate and it is the strongest property here. `releaseguard` reads
`Release-Override:` trailers only via `git cat-file tag`, and only when the tag is
annotated (`tools/releaseguard/main.go`, `guard.go`) — precisely so a lightweight tag's
*commit* message can never reach `parseOverrides`. So a caller of `deskrelease` **cannot
author a waiver by any route**. The override channel is not relocated into this binary;
it is structurally absent from it. "Whoever composes the tag message can self-author
waivers" stops being a question you have to answer.

**What it costs, stated plainly.** `releaseguard`'s three waivable checks —
`behind-main`, `version-order`, `tree-unchanged` — become **unwaivable in practice for
anything cut with this tool**. That contradicts `cut-release/SKILL.md`'s standing
instruction ("Annotated (`-a`), always"), and a releaser needs to know it *before* the
guard refuses, not after. `on-main` and `tag-format` were never waivable and are
unaffected.

**When a waiver is genuinely warranted** — the two cases `releaseguard` was built for are
a hotfix off an older line (`behind-main` + `version-order`, e.g. patching `0.3.x` when
`0.5.0` is already out) and a re-cut after a bad upload (`tree-unchanged`). Neither is
routine, and neither can be done with `deskrelease`. The answer is **not** to add an
override flag to this tool — that would rebuild the channel it just closed. It is that a
waived release is a **human action**: Ada cuts an annotated tag with the `Release-Override:`
trailers by hand, under the same review the trailer text is meant to receive. The tool
covers the routine path (tag current `main`, no waiver) and refuses to be the vehicle for
the exceptional one.

**The `workflow_dispatch` release path (2026-08-02) closes the channel the
same way.** All three release workflows now take a `version` input and cut the tag inside
the publishing run. That tag *is* annotated (`git tag -a`), but the annotation is composed
by the workflow — `<component> <version> (dispatched by <actor>)` — not supplied by the
dispatcher, so it can carry no `Release-Override:` trailer either. A hand-cut annotated
tag pushed the original way remains the only route to a waiver, which is the intended
shape: the exceptional path stays human.

**One interaction to know about.** Because dispatched tags are real tag objects,
`getRef` (`cmd/deskrelease/github.go:167`) sees `object.type == "tag"` and returns
**unverifiable** rather than a commit sha — and it does so at `cut.go:184`, *before* the
branch that compares where the tag points. So `deskrelease cut <tag>` aimed at a version
already cut through the dispatch path always exits **6 (unverifiable)**, where the same
name as a **lightweight** tag would take one of the two outcomes in the "existing tag" row
above: **0 (noop)** when it already points at the current `main` HEAD, **5 (refused)**
anywhere else. Nothing is written on any of the three, so "never move a published tag" is
untouched — the tool simply can no longer tell the two cases apart. Three things follow,
and only the first is cosmetic:

- **The message is less specific.** "points at a `"tag"` object, not a commit" names the
  ref shape, not the release fact.
- **The exit is non-zero where it used to be 0.** Re-running a version already cut is no
  longer a quiet noop, so anything treating `deskrelease cut` as idempotent must expect an
  exit 6 for a dispatch-cut tag.
- **It charges the outward-write budget.** `unverifiable` is one of the two classes that
  do (top-of-file table): the call is assumed to have possibly reached the remote. `noop`
  and `refused` charge nothing. Repeated re-cut attempts against a dispatched tag therefore
  spend a real release budget for a write that could never have happened.

**The NOOP branch is unreachable for dispatch-cut tags — but the case it was written for
is not.** `cut.go:169-176` keeps the noop so a transient error cannot burn a version: if
`POST /git/refs` errors *after* GitHub created the ref, the retry sees the tag already at
main's HEAD and exits 0 instead of refusing. That protection is intact, because a ref this
tool creates is always **lightweight** — the retry still reads `object.type == "commit"`.
What is gone is the same courtesy for tags `deskrelease` did **not** create: a
dispatch-cut (annotated) tag re-offered to `cut` is exit 6, whether or not it sits exactly
where the cut would have put it. Peeling `^{commit}` in `getRef` would restore it; that is
a code change, deliberately not made here.

**`--dry-run` changes none of the above.** The dry-run stop is at `cut.go:233`, *below* the
existing-tag branch, so a rehearsal against a tag that already exists returns that branch's
outcome (0 / 5 / 6, audited `noop` / `refused` / `unverifiable`) and never the meter-exempt
`dryrun` class. The flag only reaches `dryNoop` when the tag is still free — which is the
case it is for.

**Release notes.** The tool writes none, intentionally. The release body is produced by
`release-desk.yml` / `release-statusgen.yml` from the tag event; the assets and
`checksums.txt` are the deliverable that consumers pin. An empty body is the status quo
for tags cut this way, not a regression introduced here — and a notes string would be one
more caller-composed field on a path whose whole point is that no caller composes text.

```bash
/opt/desk-tools/bin/deskrelease cut desk-tools/v0.1.4 --dry-run   # validate + report, write nothing
/opt/desk-tools/bin/deskrelease cut desk-tools/v0.1.4
```

Allow-list rule this makes safe: `"Bash(/opt/desk-tools/bin/deskrelease cut *)"` — the
**absolute** path, for the two reasons given above. A rule naming the bare `deskrelease`
would be inert, because that is not how the tool is invoked.

**Tests.** 86 subtests; every refusal path is proven to refuse AND proven to have written
nothing. The suite is mutation-checked with `muhar` — 19 mutations plus a positive
control, all CAUGHT, 0 NOT-CAUGHT, 0 could-not-mutate.

## deskclaim — the flock-backed claimable-action lock (#287)

`cmd/deskclaim` is the CLI over the canonical claim primitive (`deskkit/claim.go`). It is a
mutual-exclusion **LOCK**: it decides who owns a handoff so two racers cannot both dispatch,
route, file, close, or verify the same item.

```bash
deskclaim acquire --kind dispatch --item stream-a/01 [--branch B] [--owner O] [--repo R]
deskclaim release --item stream-a/01
deskclaim list
deskclaim stale   --item stream-a/01 [--repo R]
```

`acquire` exits **0** when the claim is acquired (a fresh create, or a stale reclaim), **5**
when a live holder already owns the item (do NOT proceed), and **6** when the lock could not
be held or the claim could not be read/written. That exit-6 is the load-bearing contract:
**no path may degrade to "proceed unclaimed / assume free."** A lock this process cannot hold
is `Unverifiable`, never a silent success. When it takes over a stale claim its stdout says
`reclaimed` (not `acquired`) and its audit line carries `reclaimed age=<m>m ttl=<m>m
prior-owner=<o> because=old-no-live-signal`, so a later sweep can see the reclaim happened
through the tool — under the flock — rather than by hand.

`list` preserves readable claim rows, but exits **6** if any claim file could not be
read or parsed. Its diagnostic names each skipped file and says the listing is incomplete;
a partial listing never means an item is free. The library returns those readable claims
alongside a typed `ClaimListError` carrying skipped basenames and the underlying causes.
`deskroster list` retains valid rows and marks ownership unverified; `scanloop plan` shows
unknown claim states and exits 6. Recovery and liveness may still compare-and-delete an
individually readable claim under the existing lock; unreadable claims remain untouched.

### Branch liveness — reclaiming a `--branch` claim through the tool (`stale` + the probe)

A claim recorded with `--branch` is protected from age-only reclaim: `deskkit.isStale` will not
steal it unless a probe can PROVE the branch is no longer doing live work. Before the probe was
wired into the CLI, no such proof was ever supplied, so **every `--branch` claim was
un-reclaimable through the tool at any age**, and the only exit left was a hand-delete of the
claim file — which bypasses the directory-wide `flock` that closes double-dispatch. **A
hand-delete of a claim file is never the remedy; run `deskclaim stale` then `deskclaim acquire`
instead** — both take the lock, both leave an audit line.

`deskclaim stale` is the **read-only** verdict — it computes exactly what an `acquire` would
decide but never acquires, releases, or rewrites (the claim file's bytes and mtime are
untouched). It prints one line:

```
item=<I> age=<m>m ttl=<m>m branch=<B|-> holder=<owner> verdict=<stale|live|unreadable> because=<…>
```

| `verdict` | exit | meaning |
|-----------|------|---------|
| `stale`      | **0** | reclaimable — old, and every readable liveness signal says the branch is inactive |
| `live`       | **5** | do NOT reclaim — inside the TTL, or a signal proves the branch/session is alive, or a required signal could not be read |
| `unreadable` | **6** | the claim is missing (nothing to reclaim) or could not be read — never reported as stale |

The `because` vocabulary (the reason for the verdict):

| `because` | verdict | why |
|-----------|---------|-----|
| `age-under-ttl`             | live  | the claim is younger than its TTL (`deskkit.DefaultStaleClaim` = 120m); the age floor decides before the probe runs |
| `branch-checked-out:<path>` | live  | the branch is checked out in a registered worktree of `--repo` at `<path>` |
| `beacon-live`               | live  | the owner session re-stamped its roster beacon within the 60-minute freshness window |
| `no-repo-cannot-prove`      | live  | a required liveness signal could not be read — `--repo` is absent or not a git repo, or the roster beacon dir is unreadable — so inactivity cannot be proven (fail-closed) |
| `old-no-live-signal`        | stale | old, and every readable signal says the branch is not doing live work — reclaimable |

**Fail-closed composition (the load-bearing rule).** A branch is judged INACTIVE only when
EVERY signal the probe can actually read says so; a signal it could not look at counts as
ACTIVE. The probe reads two signals and never contacts the forge: (1) is the branch checked
out in a registered worktree of `--repo` (`git worktree list --porcelain`)? (2) does the
claim's owner session have a fresh roster beacon? The only path to `stale` is: `--repo` is a
readable git repo **and** the branch is checked out in none of its worktrees **and** the
beacon dir is readable **and** the owner's beacon is gone. A branch that exists only on a
remote — a worktree on another machine — is invisible to the local `git worktree list`; that
is why the beacon is a second, independent signal, and why an unreadable beacon dir keeps the
claim `live` rather than stealing it.

**Scope boundary.** This probe governs only the machine-local claim files under the config
home's `claims/` dir. The `dispatch` kind's cross-machine form — the forge ref
`refs/heads/dispatch/*` written by `tools/dispatch-claim.sh` — is OUT OF SCOPE: its reclaim is a
forge-side decision with no TTL in this library, and `deskclaim stale`/`acquire` never touch it.

**Why a binary and not a shell line (the #146 close).** The atomic-claim idiom used to live
in a shell `(set -C; … > "$f")`. The `writeguard` hook blocks the `>` redirect, so an agent
falls back to the Write tool — a blind overwrite with **no `O_EXCL`** — and every racer
"succeeds": double-dispatch. `deskclaim`/`deskkit.Acquire` do the create-or-reclaim under a
directory-wide `flock`, so atomicity lives where the hook cannot force it away.

**Schema unification (#278 item 2).** Three disjoint on-disk claim shapes used
to coexist — loopengine's `{itemID,runner,branch,claimed}`, deskroster's `{brief,session,ts}`,
and the bash idiom's `{brief,repo,session,ts}`. The canonical WRITE shape is now
`{kind,item,owner,branch,ts}`, and the READ is tolerant: `deskkit.List` maps every legacy
field name onto the canonical fields, so `deskclaim list` and `deskroster list` surface every
claim regardless of which writer wrote it. `loopengine.Claim/ReleaseClaim` are thin delegates
over `deskkit.Acquire/Release` (Kind=`dispatch`), so the verifyloop/worker-desk dispatch
paths keep their exact behaviour on the shared primitive.

## The adapter layer — `deskboot`, `deskdispatch`, `deskflip`

`deskdispatch` now generates help with Cobra. Use `deskdispatch --help`,
`deskdispatch --stamp-only --help`, `deskdispatch --check-verifier --help` or
`deskdispatch --attest-verifier --help`; `help --stamp-only` also selects mode help.
Help and version do not read configuration or credentials. See the
[compatibility matrix](../../docs/streams/desktools-v2/dispatch-cli-matrix.md) for
flag precedence, preserved callers and the shared syntax-error exit 2. Domain
refusals retain their existing exit codes.

Three verbs sit between a desk loop and the tools it drives. Each corresponds to one seam
in the drain engine's contract — the pre-loop **boot**, the per-item **Dispatch**, the
per-result **Land** — and each replaces a block of operating prose that used to be carried,
and re-interpreted, once per desk role.

```bash
deskboot <role>        [--root DIR] [--repo OWNER/NAME] [--quiet] [--dry-run]
deskdispatch <item>    [--tier strong|any] [--kit worker|review|verifier] [--claim-root DIR] [--prompt-file F] …
deskflip <N>           [--repo OWNER/NAME] [--quiet] [--dry-run]
```

**Why verbs and not prose.** The boot ceremony ran to 40–90 lines in each of five role
skills; the per-item dispatch ceremony to about 150; the flip conditions were narrated
rather than checked. Five copies of one procedure drift, and a condition that is narrated
is a condition someone re-derives by hand under time pressure. The repeatability aim is
that **two sessions running the same desk behave identically because the machinery is
computed, not re-interpreted** — after which the prose holds only judgment calls and
rulings.

**They are ADAPTERS, not engine hooks.** A loop's `Dispatch`/`Land` implementation calls
them; they do not extend the engine's contract, and they never import its Go API. Desk
skills and desk sessions bind to this **CLI surface**. That is the dependency direction that
ends prose-vs-binary drift — prose → CLI → engine — and it is what lets the engine's
internals (and even its module home) change without a rewrite anywhere else.

**Stamp after the PR opens.** A worker dispatched before its PR exists leaves the model
stamp PENDING. The dispatching worker-desk sends the new PR number and the actual selected
model/tier from its real dispatch receipt to the coordinator desk (`the-desk`). The coordinator
runs the following command; both worker-desk and its child worker are refused directly:

```sh
deskdispatch --stamp-only --repo example-org/project --pr 42 --model gpt-6.1-sol --tier strong
```

Pass the original `--kit` for a non-default kit. The session's bound dispatcher role must
match that kit's stamp writer; worker sessions cannot self-attest. Sharing a `DESK_SESSION`
for claim custody does not establish dispatcher authority. Never change session identity to
make this command pass. This path acquires no
claim, allocates no worktree, invokes no lifecycle hook, registers no roster entry and
launches no worker. It does not revive a released review claim. `--model` and `--tier`
are explicit, never inferred from an old stamp or a model-name lookup.

**Worker pre-work attestation (opt-in, `--attest-worker`).** Without the flag a fresh
worker dispatch reports its stamp PENDING, as above. With it,
`deskdispatch <item> --kit worker --model gpt-6.1-sol --tier strong --brief <path> --attest-worker`
gives the run a stamp target before any PR exists. Step 5 creates a dispatcher-authored
`[worker-attestation] <run>` issue whose immutable JSON body binds a random run identifier,
the repository, the claim key, the kit, the dispatched branch, the worktree's base commit,
the source (the repo-relative brief path and its content digest, or an `issue-<N>` item's
number and body digest) and the selected model/tier. The record is stamped with the
authoring pair under the existing desk custody, closed and read back before the prompt is
emitted. Refusals: a non-worker kit, `--pr`, no `--model`, no source, or a roster binding
desk and worker to one actor (exit 5, before the claim). A failure to create, stamp, close
or read the record back emits no prompt, releases the claim and exits 6. The worktree is
kept, and the abandoned record stays open. An open record never binds a change, and
`ListOpenIssues` excludes the reserved title when the bound dispatcher authored it, as for
the verifier record. `--dry-run` prints the plan and writes nothing.

The prompt hands the worker one exact `Worker-Attestation: <repo>#<N> run=<run>` line for
the draft PR's description. The PR's own authoring stamp is still the coordinator's
post-open `--stamp-only` call, with an explicit `--model`/`--tier` (and optionally
`--attestation <N>`). That call reads the record the change names. It refuses (exit 5,
nothing written) when the record's repository, kit, branch or model/tier disagree with the
change or the stated selection, when `--attestation` and the description name different
records, or when the description carries a malformed or duplicate line. An unreadable,
open, edited, PENDING or unstamped record is never admitted. The change stamp is never
inferred from the record: the record only constrains it. A change that names no record
takes the plain path above, unchanged.

A change re-cut onto a new branch cannot be stamped against its original record, and no
verb re-attests an open change (#8380). Close the re-cut change and dispatch the item fresh
with `--attest-worker`, so the new run's record binds the branch the dispatcher allocated
before any work. `deskboard prs` and both ready-flip verbs report such a change with the
`--stamp-only` refusal and print no fix line. The reasons are in
[docs/desk-tools/deskdispatch.md](../../docs/desk-tools/deskdispatch.md).

**Two label pairs (#2760).** A worker kit (the default) writes the AUTHORING pair,
`authored-model:<slug>` + `authored-tier:<tier>`: which model the coordinator launched to
write the change. `--kit review` writes `dispatched-model:<slug>` + `dispatched-tier:<tier>`:
the review session's attestation. Each stamp reads, removes and verifies only its own pair,
so neither overwrites the other. Before the split both wrote `dispatched-*`, and whichever
ran later replaced the other. A full worker dispatch with `--pr` writes the authoring pair
too. The verifier kit retains `dispatched-*` for validation and stamp-only; normal
verifier dispatch uses its separate issue-attestation path.

The model slug vocabulary remains open. `gpt-6-astra` and `gpt-6.1-sol` are preserved;
`gpt-6-1-sol` is a distinct accepted literal, not an alias. Use the exact harness selection.
Existing label normalization (lowercase and trim) remains shared with ordinary dispatch.

The existing stamp step owns both modes: absent stamps are applied, an identical accepted
pair is a verified no-op, and partial/conflicting/foreign/unattributed stamps are repaired
from the supplied selection through `ReStampRemovals`. A failed label or timeline read
returns unverifiable before mutation. Writes are followed by label and timeline readback;
only the exact pair accepted by the applier-aware reader for that kit's pair
(`AttestedModelStampOf` for `dispatched-*`) produces an applied-and-verified receipt. Failed or unobserved writes return exit 6; retry with the same selection after
investigating the failure. No receipt claims execution surveillance or invented provenance.
`--dry-run` prints the read-derived plan without mutation or audit append.

Real invocations record `verb=stamp-only` in the standard desk audit log, including the
repo, PR, requested model/tier/kit and the verified result or refusal. The downstream
capability floor (including review posting and ready-flip) and auto-lane reader still read
`dispatched-*` only, with their existing applier-aware semantics. They never read
`authored-*`, so an authoring stamp does not satisfy a review floor. Legacy `deskrestamp` remains the separate,
cutoff-gated migration that preserves existing content; its provenance rules are unchanged.

**Verifier pre-work admission.** A verifier has no result yet and needs no PR to start.
`deskdispatch <item> --kit verifier --model gpt-6-astra --tier strong --brief <path>`
creates a typed, dispatcher-authored attestation issue for the allocated detached worktree.
Its immutable body binds a random run identifier digest, repository, exact merged-main
commit, brief/content digest and selected model/tier. Existing desk custody owns both
issue creation and the shared stamp applier; the verifier desk and child may share the
verifier App, but that App never becomes stamp authority. Configurations binding desk
and verifier to the same actor refuse this attestation. Existing PR self-stamp rules stay
unchanged. No record claims execution surveillance or a verification result.

**Cross-repository tracking (#2485).** Keep `--root` and `--repo` on the
deliverable repository, with `--claim-root` on the tracking repository and `--brief`
pointing to its absolute brief path. The immutable tracking brief must declare that
deliverable through `deliverable_repo`, registered `homed-in`, or its registered
`files:` aliases. Both checkouts must be at fetched `origin/main`. Before materializing the isolated
tracking tree, Git 2.41 or later reads its immutable attributes: filter-backed trees,
submodules and executable post-checkout hooks refuse before checkout programs run.
Version 2 of the
attestation binds the deliverable repository/commit/home separately from the tracking
repository/commit/brief/plan/home. Same-repository runs retain version 1.

The dispatcher creates an isolated tracking checkout outside both source roots and
retains its exact location in local run metadata. The tracking repository owns the
attestation issue, Evidence and outcome records; no tracking file is copied into the
deliverable tree. Private tracking with a public deliverable, and two separate private
repositories, are supported. Exposure ranks private < internal < public, and the tracking
repository may never be more exposed than the deliverable: an internal tracker refuses a
private deliverable, and a public tracker refuses a private or internal one. Unknown
visibility on either side refuses. Prompts and packets are local, owner-only files outside
Git trees; they must not be published. The packet names both immutable revisions, reads
its brief/history from tracking, and checks both heads before returning.

`--check-verifier` returns the local `BriefRoot` and the admitted deliverable home
(`SourceHome`) after admission. `statusgen verifyrun --brief <tracking-relative-brief>`,
run from the deliverable home, reads the admitted tracking brief and writes its Evidence
there while Verify rows execute in the admitted deliverable home and nowhere else: the
row root is that home whether or not `--root` is given, and an explicit `--root` (or an
admission root) naming any other directory, the tracking clone included, is refused
before a row runs.
For `deskevidence`, keep `--root <deliverable-home>` and select the **tracking** repository
and branch; only the isolated tracking brief's Evidence and permitted index row may
change. Refresh landed Evidence bytes in `BriefRoot` without moving either admitted HEAD.
A verified outcome then checks its closure at the exact landed tracking commit. The
`BriefRoot` clone's own `origin/main` is not the tracking repository's fetched main, so
`deskevidence` fetches that repository's `main` (and a non-`main` landing branch) through
the clone's HTTPS origin into private `refs/deskevidence-fetch/*` refs under the session's
token role, and uses that `main` as the landed baseline. No other ref moves. An origin
that is not plain HTTPS, or a failed fetch, refuses the verified landing.
The native/interim adapters carry the same two-repository binding through queue, launch
and landing; native ACP's filesystem fence remains the deliverable home. `statusgen verifyrun`
itself no longer runs a brief of another repository.

A failed/blocked outcome's `sha` names its landed tracking Evidence commit. Its
`file:` inputs describe tracking files, while `repo-source:<owner/name>` binds the full
observed deliverable commit. Delivery PRs for that source must also be ancestors of the
admitted commit. The offline wake reader requires a configured root with the right origin
and a clean readable tree. Any new clean deliverable commit, including an unrelated or
empty commit, wakes this conservative manifest; tracking input changes also wake it.
Missing, wrong or dirty roots are could-not-check. Older readers cannot establish
unchangedness for the new key. Explicit-recheck receipts keep their existing predicate.

A brief may declare paths in more than one sibling repository (`../one/a.go`,
`../two/b.go`). Prepare binds each further declared sibling, beside the deliverable
source, to its configured root's fetched `origin/main` in the attestation's
`SiblingSources` field (`owner/repo@<40-hex>`, comma-joined, sorted), and the outcome
record carries one `repo-source:<owner/name>` key per bound sibling. Each sibling's
declared paths are covered only by that sibling's own key; delivery PRs in a bound sibling
must be ancestors of that sibling's commit. A sibling without a single configured root at
its fetched `origin/main`, or one a public tracking repository may not name, stays
unbound, and in a cross-repository run its paths still refuse the record; prepare prints
one `NOTICE` per unbound sibling naming it and why.

**Context `files:` shapes a verifier home records (#5097).** Three shapes no longer
refuse the outcome record. This narrows a refusal; everything else stays refused.

- **A sibling path in a single-repository run.** When the run binds no repository at all
  (no `repo-source:` key), each `../<sibling>/<path>` declaration is recorded as
  `declared:<decl>` = `unbound`. It is never resolved against the home tree. No wake
  reader resolves that key, so the receipt is could-not-check, never unchanged, until a
  local input changes. A marker beside any `repo-source:` key, a marker for a path the
  brief does not declare as a sibling, or any other value refuses. A cross-repository run
  with an unbound sibling still refuses.
- **A trailing `**` glob.** `<dir>/**` (one final segment, after a literal directory
  with no other glob character) selects every file below `<dir>` at any depth, keyed
  `scope:<dir>/**`. Mid-path `**`, `**` glued to a name, a bare `**` and a sibling's
  bare `../<name>/**` still refuse. `../<name>/<dir>/**` is a sibling declaration.
- **One trailing sentence.** A single line at column zero, after a list whose last line
  was a `- ` bullet or ended in `.`, and the block's last line, is an annotation when it is
  a plain sentence: printable ASCII, at least four words, a capitalised first word of
  letters, one final `.`, no list or quote marker, none of
  `` ` * _ { } [ ] < > | \ , ; + ( ) : " # ? ! = $ & @ % ~ `` and no `..`. A word holding
  `/` or `.` must name a declared path or a directory above one, and every declared path
must hold a `/` and must not end in `.` (a short name, or an unbackticked inline tail that
kept the closing full stop, refuses the block). The sentence declares
  nothing. Any further line in the same block refuses, as does a sentence the rules do not
  fit.

Malformed entries inside the list still refuse: an empty path, an absolute path, any `..`
other than the exact `../<sibling>/<path>` form, a `.git` segment, whitespace or control
characters, `\ : < >`, `...`, an unclosed quote, annotation or brace, an unsupported tail,
and every fence, HTML and heading ambiguity.

Fetch every declared sibling root (and check out its `origin/main`) before prepare: a
sibling bound at a stale `origin/main` makes a later Evidence landing refuse any of that
sibling's delivery PRs merged after the bound commit, naming the repository, the merge
commit and the bound source. The fix is a fresh fetch and a new run, never a relaxed join.

Migration: `wake_schema` does not bump. The key vocabulary is unchanged; a record simply
carries more than one `repo-source:` key, and every reader since the key was introduced
evaluates each one independently. A reader older than the key reads every
`repo-source:` key as could-not-check, never unchanged. The attestation body is
strict-decoded, so a reader older than this change refuses a body carrying
`SiblingSources` rather than ignoring it; upgrade readers (`deskevidence`, `verifyloop`,
`statusgen`) before dispatchers. Single-repository and single-sibling bodies omit the
field and render byte-for-byte as before.

Recovery retains the original nonce, source home and isolated tracking home, including
a lost issue-create response. A legacy failure with no record or missing association
provenance is could-not-check: the tool cannot reconstruct the original run and never
creates a replacement under the name of recovery. Neither a refused dispatch nor a
successfully stamped association is a verification result.

Successful readback closes the record before the prompt is emitted. `ListOpenIssues`
excludes its reserved typed title only when authored by the bound dispatcher, across
issueboard, deskread, deskinbox, deskmonitor and deskboard intake/work scans, including
the create-to-close window. Direct typed reads
and exact-run recovery search remain available for audit. The record uses the existing
model/tier labels, not a second model vocabulary.

Before any Verify row, run `deskdispatch --check-verifier --root <home> --brief <path>`.
`statusgen verifyrun` does this automatically in a verifier session or an attested worktree;
its dry-run still executes commands and therefore needs admission. `--check` only audits
existing witnesses. The native verifier adapter gates before spawning; the interim adapter
requires its `--root` (the scan root) to be the already-attested verifier home before
invoking its feeder. Both check again before landing. `deskevidence` also reads the same
binding, at its `--root`, before any outcome or Evidence write, and carries
`Verification-Attestation` into its Evidence draft. Land from the dispatched verifier home:
`deskevidence <owner/repo> <branch> --root <home> --brief-path <brief> --evidence-file
<absolute fragment outside the home>`; the stream-index flip lands from the same `--root`
after the desk (never the verifier, whose `--check-verifier` refuses any stream-index
change) edits this brief's own row in the home's tracked index file, and an outcome record
names an absolute file outside the home. Before an outcome record, refresh only the brief in
the home from the target branch; moving the home's HEAD refuses admission. Edits to the brief's Evidence section preserve
admission. The stream index is a source file until Evidence landing, when it may carry only
this brief's own row's lifecycle cells (Status, Verified, Reviewed); another row, prose or
this row's authoring cells refuse, and if another row moved on the target branch after
dispatch the outcome record refuses and the brief is re-dispatched (a new record and stamp
from fresh main; Evidence already landed is kept). Admission binds the home's index to the
attested tree (same paths, modes and blobs, no staged change) and renders each file from
the attested commit with that commit's own attributes (`--attr-source`) and the checkout
conversion pinned in the dispatch record; a home carrying its own attributes file refuses,
and the global and system attributes files, a configured attribute tree and later
conversion config are not read. The home must be its own git work tree: git's resolved
work tree must be the home, and a configured work tree (`core.worktree`, at any scope,
including the worktree's own config) or a bare setting refuses, so a row's git cannot read
files other than the ones admission compared. Rendering a converted file needs git 2.41 or
later; an older git refuses any file that differs from its blob rather than render it from
attributes the home could move. That refusal says the home cannot be admitted on this git
(which cannot tell a converted file from a changed one); re-run on git 2.41 or later, where
only a real change refuses, never relax the check. Inherited `GIT_*` variables are dropped for every
admission read. Out of scope: config that changes how a Verify row presents or matches
content (diff drivers, pagers, aliases, grep settings) and refs other than `HEAD`, which
the refresh flow moves by design.

**Several runs in one change.** `deskevidence batch <owner/repo> --manifest <file>` lands the run
records of a round in one commit and one draft change on `verify-desk/batch-<window>`. The manifest is
a JSON list of `{"run_record": "<absolute file>", "root": "<verifier home>"}`. Each entry passes every
check of `--run-record`, then all are judged together; one that is refused, cannot be checked or has to
wait is printed with its reason and left out. The commit and the change carry the
`Verification-Attestation` of every entry. A branch or change that is already there is never written
again. `--drop <stream>/<NN> --branch <branch>` takes one entry out while the change is a draft
and its head is a commit of the verifier. GitLab cannot pin such a removal to the head, so there it is refused.
The roster key `ASSAY_EVIDENCE_BATCH` (`~/.config/assay/roster.env`, file only) sets
`<window>/<most entries>`; unset is `15m/10`, and a malformed value refuses the batch.

Write logs, binaries and other
outputs outside the admitted source worktree; additional files (including ignored files)
refuse admission at execution and Evidence landing. Keep the worktree detached; changing
the source commit or Verify commands refuses admission. Missing tools, absent/PENDING stamps, stale sources, edited records and unreadable
provenance are non-success. Container verification needs the same readable worktree binding;
no environment override or caller-supplied receipt bypasses it.

Failed dispatch emits no verifier prompt, releases the claim and retains the worktree and
run metadata for recovery. The coordinator can run `deskdispatch --attest-verifier --root
<home>` without claim acquisition, allocation or launch. It reuses the exact record and
selection. A lost create response is recovered by the persisted run identifier; if that
record is not yet readable, recovery refuses instead of creating a duplicate. Recover,
reacquire the original claim, then admit and launch the same run. Abandoning a failed run
requires reconciling its typed record before deleting the retained worktree. `--dry-run`
mutates nothing and grants no admission. A genuinely new pass gets a new run identifier.

**Re-review preserves earlier evidence.** Every `deskdispatch --kit review` allocates a
fresh detached worktree with a bounded random directory suffix, even in the same desk session.
The original PR/lane claim key stays unchanged, so a live holder still blocks a second dispatch.
`--branch` is refused for reviews. Re-run the ordinary ceremony with the actual `--model` and
`--tier` before resuming the original reviewer; give it the new emitted kit and complete prior
finding records. The existing claim, reviewer credential, hook, and model-attestation gates
still apply. Keep old reviewer worktrees and their evidence; their eventual cleanup is separate
work governed by `deskwt`, never a prerequisite or an automatic side effect of re-review.

**The dispatch packet — one read-ahead file per dispatch (#2437).** A dispatched reviewer
used to spend its first dozen calls fetching the same things: the change, its description,
the checks, the earlier verdicts, the diff, the touched files. `deskdispatch --kit review
--pr N` now reads them **once**, at dispatch, and writes one Markdown file. The assignment
gains exactly one line:

```
Packet: <absolute path>
```

```bash
deskdispatch project--pr-42 --kit review --pr 42 --repo example-org/project --prompt-file /work/pr-42.md
# stdout: /work/pr-42.emitted.md   the path of the assignment, carrying "Packet: /work/pr-42.packet.md"
# → /work/pr-42.packet.md          the packet, mode 0600
# /work/pr-42.md itself is the caller's file and is never written
```

**`--prompt-file` names the caller's file and is never modified (#2749).** The assembled
assignment (tens of KB) goes to a NEW sibling, `<F without extension>.emitted.md` (mode `0600`,
replaced by a re-dispatch), and that path is printed alone on stdout. A caller that hashes or
re-reads its own task file after the dispatch gets what it wrote. The flag must name a file: an
existing directory is refused before the claim.

The emitted file is replaced atomically through an owner-only temporary file: a link at the
destination is replaced, never followed, and an existing wider mode is replaced with `0600`.
Callers must check the exit status and read the path printed by this successful invocation,
rather than read `F` or infer success from an existing emitted file. A refused re-dispatch can
leave the previous emitted file in place. Files differing only in extension share the same
emitted and packet paths; use distinct stems for concurrent dispatches. Keep `F` outside
the agent worktree, especially a verifier home: the emitted sibling is an additional file
even when the verifier packet provider declines to write its packet there.

**What a review packet holds, in order:** the head commit and the build time (at the top);
the change's number, title, author, base, head and draft / mergeable state; its description;
the brief text, when the dispatch resolves one; check and status states at the head; the
earlier verdicts of **this lane** in full (state, commit, time, body), a one-line index of
the reviewer identity's other reviews, and the reviews by every other account under their
own heading; the whole diff; and the text of each touched file as it reads after the
change. The base is given as a branch name, not a commit, and the change's conversation
comments and inline review comments are not in the packet; the packet says so.

**Who posted a review decides what the packet calls it.** A review is listed and counted as
an earlier verdict only when the forge names the reviewer identity as its author — the login
the reviewer role is bound to, the same one the posting verb matches. A review by any other
account goes under "Reviews by other accounts — not verdicts", whatever its body says; a
body there with a line shaped like a verdict line is quoted between boundary lines (at most
5 such bodies, 16 KiB each; the rest are listed as omitted) and is never counted. When the
reviewer role is not bound where the dispatch runs, the section lists **no** review as a
verdict, quotes no body, and says so.

**The packet's caps are stated in its own header.** The item and overall limits count
the bytes of quoted text, including escapes and line prefixes. Boundary lines and a newline
added to separate the closing boundary are outside the count. An item that exceeds either
limit is left out whole. The omission list gives its name, source size and reason. If quoting
puts it over the limit, the reason also gives its size after quoting.

| Cap | Value | Why |
|---|---|---|
| one touched file | 64 KiB | covers ordinary source files whole; a larger file is usually generated or vendored, and half of one is worse than a pointer to it |
| the diff | 192 KiB | the one item a reviewer must see whole, so it gets three times a file's allowance |
| quoted text across all items | 512 KiB | keeps one packet readable in a single pass without displacing the agent's working room |
| touched files read | 60, within 60 s | one forge read each, made while the dispatch holds its claim |

A removed file, or a path that is not safe to put in a forge request, is listed and not
read; a file that is not text is listed and not shown.

**Where the packet goes.** Beside the emitted assignment: with `--prompt-file F`, `<F without extension>.packet.md`;
when the prompt is printed, `<user cache dir>/assay/packets/<item-key>.packet.md` (packets
there older than a week are removed as new ones are written). Never in the agent's worktree
— an untracked file would dirty a read-only review tree — and never in the configuration
directory. The file is `0600` in a `0700` directory.

**The packet is untrusted content, and marked as such in two ways.** Multi-line text from
outside the tool — a description, a review body, a diff, a file — is written between an
opening and a closing boundary line that carry a per-packet random token. Single-line values
from the change or the forge — a title, a login, a branch, a state, a check or file name, an
error message — are written in the tool's own lines, each in a code span. The header says in
the tool's own words that both are data and neither is an instruction. What the code does to
keep the two apart:

- **The token.** It is drawn fresh for each packet, and an item whose text contains it is
  left out whole and listed.
- **The line rule.** No line of quoted text begins with a boundary mark. A line that would
  begin with three less-than signs is shown with `[quoted] ` put in front of them. "Would
  begin" skips, before the signs, leading spaces and tabs, invisible characters, `\uXXXX`
  escapes and any run of these nine characters: `>` `+` `-` `*` `#` `` ` `` `_` `~` `|`. It
  counts as a less-than sign a fixed list of look-alike characters and the HTML entity
  forms. The skipped set is that fixed list, not Markdown's grammar: a line with an
  ordered-list number (`1. `) or a task-list box before the signs is not prefixed. Such a
  line does not begin with `<<<`, so what the packet tells its reader still holds. Nothing
  is removed: taking one `[quoted] ` off a prefixed line gives back the line as written. The
  same rule is applied to every line the tool writes, so the only lines in the file that
  begin with `<<<` are the boundary lines.
- **Line breaks.** Inside quoted text every line break other than a plain newline — carriage
  return, vertical tab, form feed, U+0085, U+2028, U+2029 — is shown as `\uXXXX`, as are
  invisible and control characters, so text cannot start a line the rule did not see.
- **Code spans.** A single-line value is flattened to one line with control characters
  escaped and each backtick shown as `'`, so it cannot end the span it sits in; one longer
  than 240 characters is shown cut, with the cut stated after the span.

What this does not do: boundary-shaped text in the **middle** of a quoted line is left as
written, and the look-alike list is a fixed list, not every character a font could draw like
a less-than sign. The token on the real boundary lines is what a reader checks.

**The packet can never fail a dispatch.** The packet is not one of the numbered dispatch steps. If
it cannot be built — no credential, a forge that will not answer, a head that moved while it
was being read, a directory that cannot be written — stderr says why in one line, the
assignment carries **no** `Packet:` line, and the dispatch carries on exactly as before. A
single section that fails drops only itself and is named in the packet. Not built on
`--dry-run`. There is no flag and no configuration: an adopter gets it by upgrading.

**The packet reads; it decides nothing.** Every read goes through the typed forge surface under the
review dispatcher's credential — the one the stamp step already uses. Which review counts,
whether a check is required and whether the change may merge stay with the tools that decide
them; the packet is a snapshot, and the head it was built at is recorded so a reader can tell
when it is stale.

**Adding a packet to another kit** is a new file, not an edit: the shared half (header, caps
and omission list, boundaries, the owner-only writer, the one assignment line) is
`internal/packet`; a kit registers a provider that returns an ordered list of named sections
(`registerPacketProvider` in `cmd/deskdispatch/packet.go`; `packet_review.go` is the first).
A provider writes a single-line value from outside the tool with `packet.Code` and multi-line
text with `Content.Untrusted`; `Content.Text` keeps the Markdown it is given, so a value put
into it bare is not marked as data.

**Worker packets (#2439).** A `--kit worker` or `--kit worker-objective` dispatch gets a packet
too (`packet_worker.go`), and WHICH one follows the kind of run the dispatch already derives:
`--pr` onto an open change is a run that works that change, every other worker dispatch
implements a brief or an issue. Measured on one adopter fleet over a day (135 worker runs,
8,668 model requests), a run made a median of 20 tool calls before its first edit, and
reading the brief, the files it names, the repository's own instructions, the change, its
checks and its reviews was 25% of those calls for an implementing run and 45% for a run on an
open change — almost all of them one read per request. The packet holds what those calls
fetched:

| Kind of run | Sections, in order |
|---|---|
| implementing (no change open) | `Run` — item, repository, worktree, branch, base commit, the claim this dispatch took; `Issue` — an issue item's title, body and newest comments; `Brief` — the specification, read from the run's worktree; `Dependencies` — the board status of each brief its `depends:` names; `Repository` — the top of the tree, workflow file names, `Makefile` targets, whether a `changelog/` directory exists, and the root instruction files quoted; `Files the brief names` — each path of the brief's `files:` list (or its `write-scopes:`, when it states one) as it stands in the worktree: a file quoted, a directory listed, an absent path said to be absent |
| working an open change (`--pr`) | `Run`; `Change` — title, author, state, branches, head; `Description`; `Brief` when `--brief` names one; `Against the base branch` — whether it conflicts, and whether the base has commits the branch lacks; `Checks at head` — every check with its state, those not passing called out, and the checks the base branch requires; `Reviews and findings` — every review with its state, commit and author; the reviewer identity's reviews with each finding record's entries, those at the head and the newest two earlier ones quoted; reviews by any other account under their own heading; `Comments` — the newest eight quoted, newest first, each author marked; `Diff` |

**A worker packet is smaller than a review packet, on purpose.** Everything in a packet is read
again on every later request of the run, and a worker run makes dozens. So the caps are 32 KiB
an item, 64 KiB for the brief and for the diff, 192 KiB of quoted text in all, and at most 12
named files — against the review packet's 64 KiB, 192 KiB and 512 KiB. The rule is the same:
an item over a cap is left out whole and listed under "Omitted" with its size, and the agent
reads the part it needs at the source.

**What a worker packet does not hold, and says it does not hold.** The typed forge surface reads
neither a job's log nor review comments anchored to a file and a line, so a failing check
arrives as a name and a state and a finding arrives as its record and the review that carries
it; the packet states both gaps in the section where the reader would look for them. It does
not name "the test command" or "the lint command" either: no file states that mechanically,
so it lists where the repository states it (the brief's Verify table, the instruction files,
`Makefile` targets, workflow files). A path the brief names in another repository is listed
as omitted, never read from a sibling checkout. And it folds no finding ledger: which finding
still blocks is decided by the tools that decide it, and the packet repeats each record as
written.

**A review is the reviewer's only by its author.** A change's author can post a review on it,
and so can anyone else who can read it; such a review can carry a finding record of its own
that calls every finding resolved. So the packet asks the forge who posted each review and
reads a finding record ONLY from one the reviewer identity posted — the same binding, through
the same lookup, that the review packet uses to tell an earlier verdict from a look-alike.
Every other review goes under "Reviews by other accounts — not the reviewer's": one line each,
no record read, and the newest five bodies quoted (16 KiB each at most) between boundary lines
under a label that says whose they are, because a run may still have to answer them. When the
reviewer identity cannot be resolved — it is not bound, or it is bound to a blank name — the
section fails closed: every review is indexed with the state, commit and author the forge
reports, none is listed as the reviewer's, no finding record is read and no body is quoted,
and the section says to read the reviews at the source.

**A finding record speaks of the commit its review is at.** An entry is called a standing
blocker when it is blocking and not resolved with evidence at the packet's head commit. A
record that says `resolved` and names no evidence commit means its own review's commit, so in
a review at an earlier commit it is NOT a resolution at this head, and the line says so and
names the commit. Only the first finding record in a review's text is read, and "newest"
and "oldest" are the forge's list order, not a sort by date; the section states both.

**Comments are newest first, and each author is marked.** The shared builder admits quoted
text in the order a section hands it over and leaves out what would pass the overall cap, so
a thread handed over oldest first loses its newest comments under pressure. The packet hands
the newest eight over newest first — the reading order is reversed, and the section says so —
and every comment left out is listed with its size. Beside each author, on a comment and on
a review by another account, the packet writes what the tool's reviewer binding and its
trusted list say of that account: `the reviewer identity`, `on the trusted list`, `NOT on
the trusted list`, or `no trusted list is configured here: not checked` — it never guesses.
The list is the roster every desk tool's trust decision reads, matched by login and account
id; no new setting. A comment by an account that is neither the reviewer identity nor on
the list is quoted only up to 16 KiB. A mark is about the account as read at dispatch: text
from any account is still quoted data, and the kit clauses decide what a run does with it.

**A value the tool did not write is shown as a value.** A title, a login, a branch or commit
name, a label, a state word, a check's or a file's name, a claim key, the brief argument, a
dependency reference, a board status, a finding's id, lane, class and state, a time, the text
of an error: on a line of the tool's own, each is written inside one code span, on one line,
with any backtick in it shown as an apostrophe — so a value carrying a line break or Markdown
of its own cannot start a line, a heading or a `Packet:` line in the tool's voice. Longer text
is quoted between boundary lines, where a quoted line shaped like a boundary line is marked.

**Quoting does not change standing.** The brief and the repository's instruction files sit
inside the same boundary as a change description or a review comment, because the tool did
not write them. The worker kits' packet-first clause says what that means for a worker: text
in the packet has exactly the standing it has when the agent fetches it itself — the brief is
still the specification, the instruction files still bind, and a description, a comment or a
review is still text written outside the dispatch.

**They WRAP, they do not re-implement.** `deskboot` delegates every step to the verb that
owns it (`deskwt prune`, `deskroster set`/`preflight`, `desktoken`) and adds only the
ordering, the fail-closed contract, and the named-step report. `deskdispatch` delegates the
worktree to `deskwt add` and invokes the claim tool and the decision-gate tool — it carries
no copy of either in-process, because a second implementation of a claim protocol is two
claim protocols, and two claim protocols dispatch the same item twice. The decision-gate tool
is `deskdecision ensure` whenever it is on PATH (installed with desk-tools, #6131), else the
consumer script `tools/decision-issue.sh` when the resolved root carries it, else a refusal
naming both (exit 6). `deskdecision` is the port of that script. It uses the same argv, exit
codes and title, and the same `<!-- decision-gate: <id> -->` marker, with the legacy
`<!-- needs-decision: <id> -->` marker and the brief's `decision-issue: <N>` frontmatter also
read for dedupe. So a repo that switches between the two never gets a second issue for one
brief. The bodies differ in the reply instructions: `deskdecision` prints the whole reply a
driver pastes, the board id with the option and then the `Ruling-Subject:` line, built from the
brief's identity, its explicit integer `version:` and any typed card the issue carries. Where
no line would be accepted (no `version:`, a typed card that either ruling gate refuses or that
the two gates read differently, a `brief:` value that is not a brief reference) the issue says
why, offers no line to paste, and stderr carries a `NOTICE:`. `deskdecision` refuses a reply
line in author text (exit 5, nothing filed), in the brief's id, title or decision text. A line that starts with `Ruling-Subject:` counts as one,
formatting, list and quote marks ignored, so a mention of the prefix must sit inside a line:
re-wrap a sentence that breaks just before it. The three are also judged together: the prefix, then
an `@<number>`, then a `card=` value, in that order anywhere in them, count as a reply line even as
plain mentions; leave out the prefix or the `card=` value. It also refuses there:

- raw HTML, or a `<` that could open it: one followed by a letter, `/`, `!` or `?`. Writing it
  without the angle brackets always works. A code span or a backslash does not exempt it. Outside
  code, `&lt;` shows a literal `<`. In the decision text, a fenced block exempts it when it starts in
  the first column, with no indented, listed or quoted fenced block anywhere in the text. A comment
  is allowed only on its own lines, starting in the first column with `<!-- ` (the space included),
  as the typed card does; beside an indented, listed or quoted fenced block it must also fit on one
  line;
- math commands: a `$` with a backslash and a letter anywhere in the same text, related or not, or a
  `$` around a code span. Describing it without the `$` always works. A code span does not exempt
  it; a fenced block does, under the same conditions as for HTML;
- a fenced block in a language it does not know as plain code (`mermaid`, for one): mark it `text`,
  and any block shown inside it too;
- link reference definitions (`[name]: ...`), and any other `]:`, such as `a[0]: x`. Writing it
  without the brackets always works. A code span or a backslash does not exempt it; a fenced block
  does, under the same conditions as for HTML;
- control characters, also written as entities, and a backtick, `<` or `>` in the id.

On top of the worktree `deskwt add` returns, `deskdispatch` STAMPS the dispatched
agent's OWN role commit identity (worker/reviewer/verifier, mapped from `--kit`) into it
worktree-scoped, through the same shared resolver `role-init` uses, so a verifier dispatched
from a desk checkout commits — and reports its runner — under the verifier App, never the
desk App the checkout carries (#1490); a `--kit` whose role has no roster identity is refused
pre-claim (exit 5) naming the kit, role and roster key, and the `worktree-create OK` line
prints `identity=<slug> <bot-user-id>`. The claim tool is `deskclaim-ref` whenever it is on PATH (installed with desk-tools),
else the legacy `tools/dispatch-claim.sh` when the resolved root carries it; both speak the
deskkit exit-code contract and the same `refs/dispatch/<id>` wire protocol, so their verdicts
pass straight through and the `claim-acquire OK` line names which one ran. The claim child
runs as the DISPATCHING role, never on the ambient `gh` login: `deskdispatch` mints (or
reuses) that role's App token through the same seam its model-stamp step uses and hands it
over in the tool's own shape — `--token-file <0600 path>` for `deskclaim-ref`, `GH_TOKEN` in
the child's environment for the script — printing neither. An exported `GH_TOKEN` wins and
nothing is minted ONLY when it is verified to BE the dispatching role's App (#1631): on GitHub,
one `viewer` read — sent only to the host the role's own credential would go to, and refused
unsent for a repo whose origin is not github.com — must return the role's App login and, when
the roster pins it, its bot user id; on GitLab, it must equal the role's PAT custody file. Any
other identity (a human login, another role's App) is ignored with a NOTICE, dropped from the
process, and the role token minted instead; an identity that cannot be read is exit 6, and a
role the roster binds no App to is exit 5, both with no claim attempted. A mint refusal is exit
6 with no claim attempted. `deskdecision` is handed no credential: `deskdispatch` passes
`--as <dispatching role>` and the port resolves that role's own credential through the deskkit
forge resolver (GitHub or GitLab), the same custody the role's other desk tools use. The decision script
shells out to the forge CLI itself, so a rule keyed on a child literally named `gh` never
covered it (#1146): it is handed the SAME credential from that one resolution, as `GH_TOKEN`
(plus `GITLAB_TOKEN` on a GitLab-served repo) in its environment, and the `decision-gate OK`
line names the source; with no credential handed over and none exported it refuses (exit 6)
rather than run on the ambient login. The scripts are resolved
under `--claim-root` when given, else under `--root`, and only when their port is not on PATH:
a repo that keeps the scripts but runs without the ports points `--claim-root` at the checkout
that carries them while `--root` stays the item's own repo — the worktree is always cut from
`--root`, and the claim itself is a ref in the target repo (`--repo`) regardless of where the
script file sits — except for a cross-repository VERIFIER dispatch, whose claim (with its
admission lease and occupancy count) is taken, released and inspected in the TRACKING repo,
`--claim-root`'s origin, where the brief, its Evidence and its outcome record land (#5999).

**Cross-repo items resolve through the alias registry, and a mismatch is a hard fail.** An item
may name the repo its deliverable lands in by ALIAS — the brief's `deliverable_repo: <alias>` or
`homed-in: <owner>/<name>` frontmatter, an `<alias>:<stream>/<NN>` item-key prefix, or the alias
segment of the brief's own brief-v2 `brief:` id (the last two name the alias the brief is tracked
under). `--brief` is resolved once — absolute, else under `--root`, else under `--claim-root` — and
supplies the deliverable, pickup checks and prompt. For a brief-shaped key the file must agree
with the key's canonical brief on ID, gate and execution tier. For a cross-repository delivery,
only the tracking checkout supplies that canonical brief. The canonical brief governs tier
admission and the human decision, including which decision issue to read. A missing record or a
mismatch stops dispatch before the claim. Every registry alias key, `repo:` value
(strict `owner/name`) and `self:` (an alias that is a registered key) is validated before any of it
reaches a claim key, a claim or token repo, or a prompt; a bad value refuses the dispatch (exit 5). The alias resolves through `graph-repos.yaml` (schema
`graph-repos-v1`) in the stream root at `--claim-root`, else `--root` — never by a repo name's
resemblance to an alias. Before admission, the token mint, the claim or the worktree: no
registry, or an alias reserved but unpublished there, is could-not-check (exit 6); an alias the
registry does not define is refused naming it (exit 5); a resolved repo that is not `--repo` or
not `--root`'s own origin is a HARD FAIL (exit 5) naming both repos, with nothing claimed and no
worktree cut. The resolved repo is the claim repo and the token's repo, a cross-repo claim key
carries the tracking alias, and the worker prompt says to run `deskpr create --root <tracking
checkout>` so the PR's `Brief:` trailer resolves against the tracking board. One narrow
acceptance: a brief with no `deliverable_repo`/`homed-in` may DECLARE a sibling deliverable repo
with an `[<alias>]` tag on an entry of its body's `files:` list (``- `[<alias>]` `../<sibling>/path` ``);
a `--repo` equal to a repo so declared — the tag resolved through the same registry, published
there — is accepted in place of the tracking repo, and `--root` must still be a checkout of it.
Every other mismatch (an undeclared `--repo`, an unknown or unpublished tag, a tag outside the
`files:` list or in a fenced example block, no `--repo` at all) keeps the HARD FAIL. An item that
declares no alias keeps the path above unchanged.

**`--cross-repo`: a brief homed in one repo, its PR opened in another** (medici-finance/assay#2748).
The flag is opt-in. The brief resolves to its HOME, the tracking alias that its item-key prefix or
brief-v2 id names. That alias must be registered, but it may be unpublished in this registry copy.
`--repo` names the repo the PR opens in. `--repo` must be published under an alias in the registry
and must be `--root`'s origin. The claim key keeps the tracking alias, and the claim, the mint and
the worktree all land in `--repo`. The prompt tells the worker to carry the exact trailer line
`Cross-repo-brief: <alias>:<stream>/<NN>` and no `Brief:` line (see `docs/desk-tools/deskpr.md`).
The flag is refused (exit 5, before anything durable) in each of these cases:
- `--repo` is missing;
- no tracking alias is named;
- a brief key is supplied without an explicit file and `--claim-root` is missing or names
  the same checkout as `--root`.
- the brief declares `deliverable_repo`/`homed-in`, since an explicit deliverable is never
  overridden;
- `--repo` is unregistered;
- `--repo` is the tracking repo itself.

A `--root` that is not a checkout of `--repo` is still the HARD FAIL.

**The phantom check is a dispatcher precondition.** A fresh worker dispatch is reconciled against
the deliverable repo's open and merged PRs by `Brief:` trailer before admission, the mint and the
claim. An OPEN PR refuses (resume it with `--pr`). A MERGED PR refuses as delivered — unless
`--rework` says the row awaits implementer rework, in which case the dispatch becomes a FOLLOW-UP
on a new branch (`feat/<item>-followup-<N>`), never a resume or a re-cut of the merged branch.
The board-side measurement of a merge in a sibling repo is a separate verb this one does not
re-implement; `siblingPhantomsFn` is the seam it plugs into once it ships.

**Fail closed, with the step or condition NAMED.** Exit 0 means the whole ceremony
completed. Every other exit names what stopped it: `deskboot` names the step, `deskflip`
names the condition. There is no partial success, no override flag on any of the three, and
no path that degrades a could-not-check into a pass.

**`deskflip` writes as the App, or not at all.** Its `app-token` condition — ordered right
after `caller-role`, before the first forge call — resolves the review role's App
installation token, and every `gh` call it makes runs under that token. When the token
cannot be minted or read it REFUSES (exit 5) naming the role and the token path; there is no
ambient-credential fallback, and a backstop inside the exec seam refuses a `gh` call that
somehow reaches it with no token. The reason is that the flip and its queue labels are
WRITES: made on the operator's own login they read, in the timeline and to everyone
afterwards, as a human decision, and unlike a failed read that cannot be taken back.

**Nothing durable is created before the caller's own flags are known good.**
`deskdispatch` validates every caller-controlled precondition — item key, tier, kit, repo,
branch, model slug, the `--gate-human`/`--brief` pairing, the wrapped scripts' presence, the
`--prompt-file` destination — in one place, `validateCallerPreconditions`, which runs BEFORE
the claim. The placement is a correctness property, not tidiness: a refusal raised after the
claim exists does not merely fail, it WEDGES the item, because the durable claim stays held
by a dispatcher that never dispatched and every later attempt is told the item is already
claimed. A mistyped flag must cost a refusal, not an item nobody can pick up until a human
deletes a ref by hand. `TestNoCallerPreconditionIsCheckedAfterTheClaim` drives the whole
table of bad inputs and asserts that *zero* processes ran.

**A PR that only authored a brief is not its delivery.** A fresh worker dispatch is refused
when an OPEN or MERGED PR already names the brief in its `Brief:` trailer (the phantom check).
The docs-only PR that WROTE the brief carries that trailer too, so before each match
`deskdispatch` reads the changed files of every PR naming the brief and sets aside one that
only authored it. Every path must be a stream board README
(`docs/streams/<stream>/README.md`), a brief file (`docs/streams/<stream>/brief-<NN>-*.md`) or a
changelog fragment (`changelog/<name>.md`), a rename is judged on both halves, and the PR must
ADD the brief's own file. Any other path, including any other document under `docs/streams/`,
makes the PR a delivery. That keeps a PR that authored a brief and delivered a document under
`docs/streams/` in the same change counted as a delivery, even though it adds the brief's file.
A PR that only edits an existing brief did not author it, so it stays a delivery too. A file list that
cannot be read, or whose length does not match the forge's own changed-file count, holds the
dispatch as could-not-check (exit 6); it is never read as "authoring". A set-aside PR is named
in a `NOTICE` line on stderr.

**Worker resume (`--pr N`).** The forge's open change supplies the source branch
and head, including in a dry-run plan. An explicit `--branch` must match it.
A real dispatch refreshes that branch on `origin`, verifies the tip equals the
reported head, and passes that immutable commit as the allocator’s `--base` with
the source remote ref as `--upstream`. The allocator rechecks the pair, creates
the branch at the commit with `--no-track`, and then sets its upstream separately;
a tracking failure rolls back the new worktree.
An unreadable or missing source/head, a failed refresh, a differing tip, or a
fork/unknown source repository refuses before the claim; none falls back to main.
Fresh dispatch still derives `feat/<item>` and starts at main; review and verifier
worktrees keep their detached mainline start. Dry runs read the forge but do not fetch.

**`--dry-run --worktree PATH` renders against an operator-stated home, verified — never
predicted.** A dry run normally shows the agent's home worktree as a not-yet-known
placeholder, on purpose: the worktree verb owns where a worktree lands, and a predicted path
in a prompt would be a second source of truth for the one value the isolation floor rests on.
But a dry run is also how a batch of prompts is previewed, and each preview then has that
placeholder substituted by hand before it reaches an agent. `--worktree` (accepted **only**
with `--dry-run`; refused with exit 5 on a real dispatch, where the home is the worktree
verb's to name) lets the verb render an operator-stated home that *already exists* — but only
after proving it, three checks all fail-closed with exit 5 and their own reason: the path
resolves under a sanctioned worktree prefix (the same two-line rule the worktree verb
enforces, no looser), it IS a registered git worktree of the item's *own* repo (both
`rev-parse --show-toplevel` equal to the path and its git-common-dir equal to the item
repo's — so a typo, a plain directory, or a clone of another repo is refused), and it is not
the shared checkout (refused by identity first, the isolation floor). A verified path is
substituted at *both* placeholder sites and echoed on the PLAN banner as `worktree=<path>
(operator-supplied, verified)`, so a transcript shows it was checked, not guessed.

**`deskflip` re-reads the verdicts, not just the head, before it mutates.** A head re-read
catches a push. It does not catch a `Security-Review: fail`, because a retraction is a
review event posted at the *same* head — so a head-only re-read reports "still current" and
flips over a live withdrawal. Both gates re-run against a freshly read review list
immediately before the mutation.

**A standing `CHANGES_REQUESTED` at head blocks — with THREE exemptions: the check-only CR, the documented body-edit re-verification, and the marked security fail (all below).**
An APPROVE posted at an *unchanged* head cannot be a re-verification: there is nothing new to
verify, and the forge's self-approval block only keys on the PR *author*, so it has nothing to
say about a third-party App re-posting at the same head. That default stands. It had no path,
though, for the one legitimate case: a CR whose *only* stated blocker was a required check
being red, where the check then went green **at the same head with no code push** — a human
applying `changelog:skip`, a flaked job re-run. The alternatives were a no-op push, which games
the very head-move rule the block enforces, or a human dismissing the review by hand every
time. The exemption clears such a CR only when **all** of:

- the CR body **declares** itself check-only on one line — `Blocked-On-Check: <check name>` —
  naming the check and nothing else. Detection is by that *shape*: no prose is ever read, because
  inferring "this CR names no other finding" from English would let a CR carrying three findings
  and the word `changelog` read as check-only;
- a later APPROVE from the same reviewer at the same head **cites the run** —
  `Cleared-Check-Run: <id>` — a per-execution id, so a re-run is a different citation and an
  older green run of the same check cannot satisfy it;
- that run is in the rollup **at that head** (structural: the rollup is read at the head both
  reviews are pinned to, so a run belonging to another head is simply absent);
- the run carries **the check the CR named**, and
- it **finished green** — the same accepted set `checks-green` uses (`success` / `neutral` /
  `skipped`, so a check a skip label turned green counts) — **after** the CR was submitted. A
  run the reviewer already had in front of them when they blocked re-verifies nothing.

Anything short of all five refuses in the wording it always had; a CR that never made the claim
refuses in exactly that wording, unadorned. Clearing the block is **not** an approval — the
reduction below it still has to find an APPROVED governing at head, so a later ordinary CR still
refuses. Both marker lines are read by the canonical verdict-marker reduction (whole-line,
emphasis-tolerant, and skipped inside a fenced code block, since both reads grant); a body
carrying two lines that disagree has established nothing and reads as no claim.

**The second exemption: documented body-edit re-verification.** A CR whose *only* blocker is the
PR body (the description asserts something false or stale) is answered by a body edit, which
never moves the head. The class admits a same-head APPROVE over such a CR only when it is
documented in a fixed, machine-checkable shape and every fact it rests on is established from
the forge, not from the reviewer's own lines (`internal/deskkit/bodyeditcr.go`, shared by
`deskflip` and `deskboard` so they cannot disagree):

- the CR declares `Blocked-On-Body: <finding-id> <body-digest>` — the finding id and the digest
  of the body it blocked on. A CR also declaring `Blocked-On-Check:` / `External-Prereq-Only:`, or
  whose typed finding block names any other blocking finding, never qualifies (a code finding
  needs a code change);
- a later correctness APPROVE by the same reviewer at the same head carries
  `Resolved-Body-Finding: <finding-id>` (the id the CR declared), `Body-Reread-Digest: <digest>`
  and `CI-Green-At: <full head sha>`;
- the re-read digest **equals** the digest of the live body the gate itself reads (re-read again
  immediately before the mutation);
- the forge's own record of the body's last edit (GitHub's `lastEditedAt`, read by the gate) is
  **later** than the CR — this, not the digests, is what establishes that the body was edited
  after the block. An absent edit time (never edited; GitLab reports none) refuses, and one that
  cannot be read is could-not-check;
- the re-read digest also **differs** from the CR's recorded digest. That is a second, narrowing
  condition only: the CR's digest is the reviewer's own value and nothing checks it against the
  body as it stood at the CR.

The digest is lowercase SHA-256 over the body with carriage returns removed and trailing newlines
trimmed — `printf '%s' "$(gh api repos/<owner>/<repo>/pulls/<N> --jq .body | tr -d '\r')" | shasum -a 256`.
Whether CI is green stays `checks-green`'s decision; the citation never substitutes for it. On
the board, an admitted row reads approved at head (with the class named in its note) instead of
`SUSPECT-APPROVAL`; every near-miss keeps the `SUSPECT-APPROVAL` suppression.

**The third exemption: the marked security fail.** Rule 2 routes a CR carrying
`Security-Review: fail` to the security lane first, so neither exemption above ever clears it: a
correctness APPROVE never clears a security fail, and a security fail carrying
`Blocked-On-Check:` / `External-Prereq-Only:` always refuses. A security pass never clears a
correctness CR either. The fail clears at the same head only when all of these hold
(`internal/deskkit/securitybodycr.go`, shared by `deskflip` and `deskboard`):

- the fail declares `Blocked-On-Body: <finding-id> <body-digest>`, read by the same parser as the
  correctness lane's. At `deskflip`, an unmarked fail standing as a CHANGES_REQUESTED at the head
  is cleared only by a new commit; `deskpost ready` does not apply that rule;
- the reviewer posted a `Security-Review: pass` at the head after the last fail, on a review in a
  state that carries a standing pass: APPROVED or COMMENTED (`deskkit.SecurityPassStateStands`).
  The decision reads the newest such pass, and it must carry `Body-Reread-Digest: <digest>`
  equal to the live body's digest. `deskpost ready` keeps its own list of the same two states,
  and a test pins the two lists to each other. A DISMISSED, PENDING or CHANGES_REQUESTED review
  carrying the pass clears nothing, and a later one does not displace a standing pass before it.
  Every security fail between the two must be marked and at the head: a later unmarked fail
  blocks, and a later fail at another commit stands;
- neither the fail, nor a later fail in the chain, nor a pass at head after the fail
  carries a correctness `Verdict:`
  line (read as `deskpost ready`'s lane classifier reads it). Rule 1 drops every security-marked
  body, so clearing a body that speaks for both lanes would drop its correctness half;
- the forge records a body edit later than the last fail, and the re-read digest differs from
  every fail's recorded digest.

A clearance applies only at its own head. Rule 2 reads a CR at the current head, and the shared
decision admits only a pass at that head. After a content-preserving head move the condition
`security-verdict` keeps the fail standing (a fail stands across a head move, and a pass counts
only at the head) until a pass at the new head. Inside rule 2, `deskflip` also requires that
condition's reduction to read a pass at head. That is a second layer that errs safe: when the
decision clears, no fail follows the clearing pass, so the reduction reads a pass at head too.

The gate cannot check that the marker is true, that the fail's whole basis was the PR body. That
is the reviewer's claim; the later pass and the forge's body-edit record back it up. On the board,
the lift no longer requires the suppressed-approve shape (the fail can be the last decisive
review), only that the reviewer's last correctness verdict at head is an APPROVED.

**An already-ready PR gets a pure no-op, or a full re-gate — never an ungated relabel.**
Writing `approval-needed` is not bookkeeping: it asserts to everyone reading the queue that
the review lane is finished and only a merge is outstanding. On a PR that is no longer a
draft that can be false (a human flipped it by hand; it was pushed to since and now carries
a standing `CHANGES_REQUESTED`). So when the label is already correct nothing is read
further and nothing is written; when the label needs changing, that write runs the same gate
as a flip and is refused by name if any condition fails.

**`deskflip` and the App-identity write path.** `deskpost ready` remains the way a flip is
recorded under the reviewer App's own identity, and it re-verifies the same preconditions
in-tool with its own credentials. `deskflip` is the **role-gated** LAND adapter for a loop
running under an operator identity. Its reduction is deliberately **narrower-granting** than
the write path's and never wider: a body carrying a security marker is excluded from the
correctness lane, any `CHANGES_REQUESTED` standing at the current head blocks whatever
followed it, and STALE and NONE are reported as different refusals because they call for
different actions.

**The prompt kits.** `cmd/deskdispatch/references/` carries `common-clauses.md` — the
clauses EVERY dispatched agent receives, emitted ahead of the class kit on every dispatch —
plus one kit per agent class: `worker-prompt.md`, `review-prompt.md`, `verifier-prompt.md`.
Between them they hold the clauses each agent must receive verbatim: the home-worktree
isolation floor, the no-evasion rule, the offline envelope and the three-state instrument
rule in the common kit; the security-gate refusal, the per-invocation body-file rule, the
fail-first review discipline and the Evidence format in the class kits. Splitting the shared
half out is the point — three copies of one clause in three kits is three clauses that
drift. The review kit is emitted per lane, read off the claim key: the security key of the
PR under review (`<label>--pr-<N>--security`) gets the security cut, in which a
correctness-only procedure is replaced by a note naming its owner; the bare PR key and its
`--correctness` form get the correctness cut; any other key — another lane's suffix, a
`--security` key whose PR is not the one dispatched — gets the whole kit, which carries every
procedure and none of those notes. The kits are **embedded**
in the binary, so `deskdispatch --version` and the clause text move together and a fleet on
one pinned release is a fleet on one set of clauses. Every clause is written GENERIC — no
private repository name, issue reference, internal document path, item identifier, or named
incident — and `kittext_test.go` enforces that mechanically, with a positive control so a
matcher that stopped matching fails rather than reporting the kits clean forever. The lane
cut's fail-first evidence is `cmd/deskdispatch/reviewlane-mutations.json`, run with
`go run ./cmd/muhar -j 0 -spec cmd/deskdispatch/reviewlane-mutations.json`.

**A worker kit is cut for the kind of run (#2439).** The two worker kits are dispatched for two
jobs: implementing a brief or an issue with no change open, and working a change that is
already open (`--pr`). The kind is derived from the dispatch, never stated by a flag, and
three things follow it (`workerkind.go`):

- **The assignment's action half.** An implementing run is told to open the draft PR; a run on
  an open change is told the change, its source branch and the head read at dispatch, to push
  to it, and never to open a second one.
- **Kit text inside a marked stretch.** A stretch between whole-line markers
  `<!-- kind:implementing:begin -->` … `<!-- kind:implementing:end -->` (or `shepherding`)
  reaches only that kind. Clause headings stay outside a stretch, so clause numbers are the
  same for both kinds.
- **The objective kit's copy of the common clauses** is not quoted a second time: every prompt
  already carries the common clauses ahead of the class kit.

Everything unmarked reaches both kinds, and that is nearly all of it: a resumed change may be
half-implemented, and an implementing run may see a review land before it hands back.
**Marking a stretch is a claim that the other kind is never bound by it — when in doubt,
leave it unmarked.** `workerkind_test.go` holds the cut to that: a cut never loses a line that
is not inside a stretch marked for the other kind, the stretches in the shipped kits are a
declared list a new one must be added to on purpose, no marker reaches a prompt, and a kit
whose markers are unbalanced or nested is refused rather than guessed at.

The same change gives both worker kits three clauses about HOW a run gathers and waits, none
of which changes what it must do: gather in few requests (read a file whole, send independent
reads together), read the packet first when the assignment names one, and wait on a check or
a review in one bounded command instead of a look per request. On the same fleet 93% of
worker requests carried a single tool call, 62% of file reads were ranged and a third were
re-reads, and runs on an open change spent a quarter of their wall-clock in separate
sleep-then-look requests.

**A review dispatch states its round and can be held (#2444).** A `--kit review --pr <N>`
dispatch reads the forge after every caller precondition and before the claim
(`reviewroundread.go`); `--dry-run` skips the read. Three things come of it.

- **The round's scope, per lane** (`reviewround.go`). The assignment's "This round" block says
  `Scope: DELTA` or `Scope: FULL PASS` and why. A lane's own verdicts are the submitted
  reviews by the reviewer identity whose body carries that lane's verdict line and no other
  lane's. The scope is a full pass on any of these, each named in the assignment:

  | reason | when |
  |---|---|
  | `no-verdict-of-its-own` | the lane has no verdict of its own on the change |
  | `verdict-already-at-this-head` | the lane's latest verdict is at the dispatched head |
  | `inter-head-diff-not-computable` | the forge cannot compare the two heads, the interval's commit list is incomplete or empty, the dispatched head's first-parent chain does not reach the previously reviewed head, a commit carries no parent list, or a commit on the chain has no complete file list |
  | `large-delta` | the first-parent chain between the heads holds more than 20 commits, or touches more than 10 of the change's own paths (its file list at either head) |
  | `merge-in-files-the-change-touches` | a commit on that chain with two or more parents changed a file the change touches, or whose merged-in side changed one, whichever way a conflict was resolved: the forge's file list for the commit, and its comparison of the commit's first parent with each other parent, are both read |
  | `path-not-reviewed-before` | the change's file list at the dispatched head holds a path its file list at the previously reviewed head did not |
  | `could-not-determine` | the change, its reviews, the reviewer identity, the lane, a head, the base branch, either file list or what a merge brought in could not be read in full; or one of the lane's verdicts names, in its own text or typed block, a different head than the forge records for it |

  The merge test does not tell a merge that resolved conflicts from one that did not: a
  merge whose own file list, or whose merged-in side, names a file the change touches is a
  full pass either way. A conflict needs both sides to have changed the file, so the
  merged-in side names it even when the conflict was resolved to the branch's side and the
  merge commit's own list, which is relative to its first parent, does not. A merged-in side
  that cannot be compared, or whose file list may be cut short (300 files or more), is
  `could-not-determine`. A reviewer that finds the stated scope wrong does the full pass
  (kit clause 19).

  **A verdict's head is checked against the verdict's own record.** The round count, the
  first-review head and the delta base are read from the commit the forge records each
  review against, and that field has been seen to disagree with the head a review's own
  text names. So for every one of the lane's verdicts the dispatcher also reads the head the
  verdict itself names. In its text that is a full commit id (40 or 64 hex digits, with or
  without one opening backtick) directly after `Head reviewed:` anywhere, after `Head:`
  opening a line, or after `at head` on the body's opening line (its first non-empty line
  that is not a verdict line). In its typed finding block it is each finding's
  `evidenceHead` and `originHead`. A head named in the text, and an `evidenceHead`, must be
  the commit the forge records for that verdict; an `originHead` must be the commit the
  forge records for that verdict or for an earlier one of the lane's. When any of the
  lane's verdicts names a different head than the forge records for it, or carries a typed
  finding block that cannot be read, the scope is `could-not-determine`, the round is not
  determined, and the gate's `lane-awaits-ruling` condition is not evaluated. A verdict that
  names no full commit id in those places changes nothing: an abbreviated id, and an id
  anywhere else in the body, are not read.
- **The lane's round** — the number of distinct heads among the lane's own verdicts and the
  dispatched head — and the head of the lane's first review. Kit clause 20 reads both: from a
  lane's fourth round, a finding first raised then in code unchanged since that head is
  advisory or an arbiter hand-off, unless it is safety-relevant. A round that cannot be
  counted is stated as not determined, and the clause is then inert.
- **The pre-dispatch gate** (`reviewgate.go`). The dispatch is refused, exit 5, with a first
  line `review dispatch HELD — <owner/repo>#<N> at head <sha>: <reasons>`, when:

  | reason | when |
  |---|---|
  | `required-check-red` | the forge served every check at the head, a check the base branch requires has reports there, and every latest report under its name is a failure: a check run that completed with `failure`, `timed_out` or `startup_failure`, or a commit status of `failure` or `error` |
  | `description-stale` | the description's `## Weight` section has a line whose first word, after list, quote and table markers, is `head`, followed by a commit id of 7 to 40 hex digits with at least one digit, and the head on the forge begins with none of the ids so declared |
  | `decision-not-ruled` | the change carries `needs-decision`, its comment and review history was read in full, and it holds nothing by the roster's blessing authority created after that label's latest application |
  | `lane-awaits-ruling` | the lane's latest own verdict is at the dispatched head, blocks, and declares only external prerequisites; each is an open item of the same repository carrying `needs-decision`; and at least one of them has no ruling recorded, by the same test |

  A hold claims nothing, cuts no worktree and writes nothing to the forge; its first line is
  the `Detail` of the dispatch audit row. The round and gate reads are read-only requests
  (GETs, and the GraphQL queries of the two trust-event reads) made under the dispatcher
  role's existing credential, the one the review packet already resolves, which the first
  read in a process may mint; there is no new credential path. The gate's forge surface
  has no write method, so a hold cannot post a verdict, mark a head reviewed or flip a change
  ready. A gate read that fails is a note on stderr and the reviewer is dispatched.

The fail-first evidence is `cmd/deskdispatch/reviewround-mutations.json` and
`cmd/deskdispatch/reviewgate-mutations.json`, run like the lane cut's spec above.

**The verifier packet — a reading aid, never evidence (#2439).** `deskdispatch --kit verifier`
writes one owner-only Markdown file and adds one line, `Packet: <absolute path>`, to the
assignment. It hands the verifier the reads it would otherwise make before running its first
row — measured on one adopter fleet at about four tool calls a run, 7 to 16 percent of a
run's requests. It does not shorten the rest, and is built so that it cannot: **a row's result
comes only from running the row at the verified commit, and nothing in a packet is
evidence.**

| Section | What it holds | What it never holds |
|---|---|---|
| Gate and risk | the brief's `gate:`, `gate-why:` and `risk:` frontmatter lines, as written | a reading of them — an absent field is shown as absent |
| Brief text | the brief from its first line up to its first Evidence heading, Verify table included; the whole brief when the tool finds no such heading, and the packet says so | the Evidence section, or any section after it |
| Verify rows | each row's `#` and Command cells, character for character | an Expect cell, a result, a prediction, output from any run |
| Earlier Evidence | the section's line count and how many sections follow it | its rows, its dates, its verdicts |
| Commits | at most 6 commits, newest first, that changed the brief file or whose message has a `Brief: <id>` line, by full id, each with the paths it changed against its first parent (at most 60) | a subject, message or date — an evidence-landing commit's subject states an earlier verdict |

The dispatcher does **not** know which commit delivered an item's work, and the packet says
so: it lists candidates and leaves the choice, and the diff, to the verifier. The history
search goes no further back than the commit that added the brief file, and never more than
2,000 commits; when it stops short of the brief's first commit the packet says so. **The
list is the newest six, and the packet says how many it left out:** on a brief verified
more than once the newest are the Evidence landings and the delivering change is older, so
the search carries on past the sixth to count the rest, and an omission line gives the
count (`at least` that many when the search itself stopped early). When the item key gives
no brief id, no commit message is searched, and the packet says that too.

It **declines** rather than guess. A table with a result-like column (`observed`, `exit`,
`status`, …) anywhere in the text the packet would carry — in the Verify section or outside
it — is not a table this tool quotes: no packet is written. A Verify section
with no table carrying both a `#` and a Command column, or with a row whose cell count
differs from its header's (an unescaped pipe in a command), gets no command list — the brief
text still carries the table as written.

**What the packet claims is what was cut, never what the rest holds.** The tool finds
headings and table headers; it does not read prose for meaning. A heading is found the way
this repository's own readers of a brief find one — the white space around the line comes
off first — so an indented `## Evidence` or `## Verify` is that heading here as it is to
them, and the one recogniser serves the Evidence cut, the Verify heading and the heading
that ends the Verify section. The cut is the first Evidence heading at any level (a numbered
or emphasised title included) and ignores code fences, which errs toward carrying less. A
brief can still record a result under a heading the tool does not take for Evidence, so the
packet never says it holds no result: it says the dispatcher ran no row, lists what it left
out, and, where it found no Evidence heading, says it **could not determine** whether the
text it carries records an earlier result.

Nothing read from the repository is written at the tool's own level except as a value in a
code span: the brief's path, a commit id, the brief id in the `Brief:` line searched for.
Each is written with the shared builder's `packet.Code`, so a path chosen by a brief's author
cannot close the span or start a line of its own, and a note that a long value was cut
stands outside the span. Everything copied whole — the gate and risk lines, the brief text,
the row commands, a commit's changed paths — is between a boundary pair, where the builder
puts `[quoted] ` in front of any line that would begin like a boundary line. The packet
lists no review and counts no earlier verdict, so no author identity is involved.

The verifier packet allows 64 KiB of quoted text per item and 512 KiB of quoted text
across all items, in addition to the limits above. Escapes and line prefixes count.
For example, the three bytes in `<<<` take 12 bytes when written as `[quoted] <<<`.
An item that does not fit is omitted whole. Its entry gives the source size and, when
quoting took it over the limit, the quoted size. The file is written
beside `--prompt-file`, else under the user cache directory, and **never inside the verifier
home**: an additional file there refuses `--check-verifier`, so a prompt file that sits in
the home gets no packet. The packet records the deliverable home's commit and reads the brief from its
attested tracking commit (the same commit for same-repository work). It is discarded if
either home moved while it was being built. It starts no process — every read is in-process through `internal/gitcore` —
and stops reading history after ten seconds. A read that fails inside a section is stated
as an omission in one of two fixed sentences; the reader's own error text is never written
into the file, and a test fails each read in turn to hold that. **Building it can never fail a dispatch:** on
any failure the dispatch prints one `packet: NOT built` line to stderr, the assignment
carries no `Packet:` line, and the verifier gathers for itself exactly as before. `--dry-run`
writes no packet. Nothing about `verifyrun`, the witness, the Evidence format, a gate, a
budget or a claim changes.

## The dispatch record — `dispatch-records.jsonl`

Every real dispatch writes one structured line saying which brief, pull request, session and
tier it was. `deskdispatch` writes a `dispatched` line after the model-stamp step (step 5).
`deskclaim-ref release` writes a `released` line after a release that removed an existing
claim. Both go to `<StateDir>/dispatch-records.jsonl` (`~/.config/assay/`, beside
`audit.jsonl`). The tool creates the file mode 0600 (the mode is set on creation only, as
for the audit log), appends to it and never commits it to git. It is not rotated, since it
gets one line per dispatch. The type, validator and writer live in
`internal/deskkit/dispatchrecord.go` (`DispatchRecord`, `ValidateDispatchRecord`,
`AppendDispatchRecord`, `MintDispatchRef`).

The keys are `schema` (`dispatch-record-v1`), `event` (`dispatched` | `released`), `ts`
(RFC3339; the time the line was appended, not the claim's acquire time, which is the instant
inside `dispatch_ref`), `dispatch_ref` (string or null), `claim_key`, `repo`, `item`, `brief` (the
brief's frontmatter `brief:` id), `kit`, `branch` (null for a detached review or verifier
dispatch), `pr`, `session_tag`, `tier` (`--tier`, recorded as its canonical lower-case token:
`any` | `strong`), `brief_exec_tier` and
`brief_effort` (the brief's frontmatter values), `model_stamp` (`applied` | `pending` |
`skipped`), `attempt_local` and `dispatch_instructions_sha256` (the sha256 of the role
dispatch-instruction text the prompt quoted, null when it quoted none;
`docs/cellctl-role-context.md` §"Dispatched agents"). A dispatch that a consumer receipt admitted
adds `consumer_receipt_digest`: the comma-joined `consumer-receipt-v1`
digests deskdispatch derived again at pickup, against main as its checkout last fetched it.
Every other line omits the key.

- A frontmatter value that is absent, unreadable or outside its grammar or vocabulary is
  null, never guessed and never recorded as the text it was.
- A `released` line carries null in every dispatch-only field and never carries
  `consumer_receipt_digest`.
- `attempt_local` is 1 plus the number of earlier `dispatched` lines with the same
  `claim_key` in THIS file. It is a local ordinal: another machine dispatching the same item
  keeps its own count. It is never a global attempt number.

**`dispatch_ref` is the join key** every other pipeline record uses to point at one dispatch:

```
dispatch_ref = <claim_key> "@" <acquired_at> "." <nonce>
```

- `claim_key` is exactly `claimKeyFor(item, repo)`, the `<id>` of `refs/dispatch/<id>`.
- `acquired_at` is the UTC time `deskdispatch` read right after claim-acquire returned 0, in
  ISO-8601 basic form `YYYYMMDDTHHMMSSZ`.
- `nonce` is 12 lowercase hex characters (48 bits) from `crypto/rand`.

Example: `assay--example-stream--28@20261006T141502Z.3fa9c01b7d2e`.

The full grammar is `^<claim_key>@[0-9]{8}T[0-9]{6}Z\.[0-9a-f]{12}$` for the record's OWN
`claim_key`. The validator also bounds the claim key to 1–226 printable ASCII bytes with no
`@`, space or control byte, so a whole ref never exceeds 256 bytes. As a single pattern:
`^[\x21-\x3F\x41-\x7E]{1,226}@[0-9]{8}T[0-9]{6}Z\.[0-9a-f]{12}$`.

Neither the claim id nor the timestamp is enough on its own:

- The claim id names the ITEM. Every re-dispatch, re-review and stale reclaim reuses it.
- The timestamp has one-second resolution, so two runs of one item can share it.

The nonce is what makes the ref per-run. If the secure source fails, the dispatch goes ahead
with `dispatch_ref` null and prints a WARNING. It never falls back to a weaker source.
`deskdispatch` also records the ref in the agent worktree as
`git config --worktree assay.dispatchRef <ref>`, next to `assay.runKey`, which is unchanged.
The prepared-dispatch audit line carries it too, as `dispatch_ref=<ref>`. `--dry-run` mints
nothing and writes nothing.

**Visibility rule.** `dispatch_ref` embeds the claim key, which contains a repo label and an
item key. `claim_key`, `repo`, `item`, `branch` and `brief` carry the same information
directly, so for a dispatch into a private repo every one of them is as unfit for a public
surface as the ref. The rule below is stated for `dispatch_ref`; it binds those fields too.
`dispatch_ref` is local state, so it appears in clear only in:

- the desk's state directory (this file and the audit log);
- the agent worktree's config.

It NEVER appears in clear on a non-private surface: a forge comment, label or review body, a
public register, or a file committed to git. A consumer that must express the join there
writes at most a sha256 of the FULL ref. That digest is a stable identifier, not a secret.

**Pairing.** A `released` line carries the `assay.dispatchRef` of the worktree it ran in, but
only when that ref is well formed and was minted for the same claim key. Otherwise its
`dispatch_ref` is null, for example when the release ran from another checkout. A `released` line with a null
`dispatch_ref` pairs with the latest earlier `dispatched` line for the same `claim_key`, as
long as no other `released` line for that key lies between them; exclusivity makes that pairing
unique. A `released` line with no such `dispatched` line is the release of a dispatch that wrote
none, for example one that aborted before model-stamp, or one claimed by hand. A null-ref
pairing is best-effort, not proof: a release that wrote no line (a stale-claim takeover, the
legacy script, another machine) can leave an earlier `dispatched` line unpaired, so a later
null-ref `released` line pairs with it instead of with the dispatch it really ended. Only a
non-null `dispatch_ref` is an exact join. A record that
must point at every dispatch of one item uses `claim_key`. A record that cannot know
`dispatch_ref` joins by PR (`repo` + `pr` + head SHA). For a fresh worker dispatch whose PR does
not exist yet, it joins by `repo` + `branch`.

**Failure is never fatal.** If a record cannot be written, the tool prints
`deskdispatch: WARNING: could not write dispatch record: …`, or `deskclaim-ref` prints its
own WARNING. It never fails or aborts a dispatch whose claim and worktree stand, and it never
changes a release's exit code.

**Known gap.** The legacy `tools/dispatch-claim.sh` writes no `released` line. It remains a
fallback for trees without the Go binary, and record writing is not ported into shell.

**Never recorded:** prompt text, the brief body, PR or issue text, tool output, transcripts,
vendor model names, or any per-person metric. No field is free text, and the validator is what
enforces it: a line whose field is outside its grammar is never written.

| Field | What the validator accepts |
|---|---|
| `claim_key` | 1–226 printable ASCII bytes with no space and no `@` (the grammar above) |
| `dispatch_ref` | `<claim_key>@YYYYMMDDTHHMMSSZ.<12 lowercase hex>`, for the line's own `claim_key` |
| `repo` | `owner/name`: exactly one `/`; each side 1–254 letters, digits, `.`, `_`, `-`, with any of them first; at most 256 bytes in all |
| `item` | an item key (letters, digits, `.`, `_`, `/`, `-`), optionally prefixed `alias:` |
| `brief` | `<stream>/<NN>` or `<cell>:<alias>:<stream>:<NN>`; each segment letters, digits, `.`, `_`, `-` |
| `kit` | `worker` \| `worker-objective` \| `review` \| `verifier` |
| `branch` | starts with a letter or digit, then letters, digits, `.`, `_`, `/`, `-`; no `..`; at most 256 bytes |
| `session_tag` | one token of letters, digits, `.`, `_`, `:`, `-` |
| `tier`, `brief_exec_tier` | `any` \| `strong` |
| `brief_effort` | `S` \| `M` \| `L` |
| `model_stamp` | `applied` \| `pending` \| `skipped` |
| `dispatch_instructions_sha256` | 64 lowercase hex characters |
| `consumer_receipt_digest` | one or more `cr1-` plus 24 lowercase hex, comma-joined |

No space, control character or invisible format character fits any row. No markdown link, URL
with a scheme, mention or markup fits any row except `claim_key` and `dispatch_ref`: the
claim-key grammar admits every printable ASCII byte but space and `@`, because
`deskclaim-ref` accepts such ids, so a quote, angle bracket, ampersand or backtick can land in
either, and a consumer encodes both on output. A bare dotted name such as `www.example.com/28`
fits the identifier rows; some renderers auto-link it. The check fails closed: a string field
with no grammar in the validator is refused, so a field added later cannot be recorded as free
text by omission.

The writer drops a value it cannot record rather than lose the line. `brief`,
`brief_exec_tier` and `brief_effort` (copied from the brief file's front matter) and `branch`
(a `--branch`, derived or resumed branch over 256 bytes) are recorded as null; `session_tag`
(from `DESK_SESSION`, or the session id) is recorded as `unknown`. `repo` and `claim_key` are
not nullable. `repo` admits every forge-name slug up to 256 bytes in all. Two kinds of
rostered or `owner/*`-admitted slug still lose their line with a WARNING: one outside that
alphabet, which no forge hosts, and one longer than 256 bytes, which a forge that allows long
project paths can host (the 256-byte cap refuses the whole slug even when each side fits). A
claim key over 226 bytes (on either side) or a released id carrying `@` does the same. A grammar fixes a field's
shape, not its meaning: a one-word `DESK_SESSION` is still whatever word the operator chose. The
tier fields accept only `any` and `strong`, so a model slug cannot land in one; the slug stays
on the PR's `dispatched-model:` label, which joins via `pr`.

The record is the dispatcher's own account. `tier` is the `--tier` flag, `session_tag` is an
environment value, a `released` line's `dispatch_ref` is read from worktree config, and
`attempt_local` counts lines already in this file. Only `model_stamp: applied` reports an act,
the stamp step's own OK. The receipt is unauthenticated. For a review, `deskpost finish` checks it against the
assigned checkout's dispatch ref and the held lease's owner and run. A missing or mismatched
receipt leaves the lease held. Dispatch can continue if writing the record fails, so the log can
be incomplete. These records support aggregate analysis per brief, tier and kit. They are never
used to rank people or agents.

## The dispatch-claim store — `ResolveClaimStore`

WHERE a dispatch claim is kept is decided in ONE place, `deskkit.ResolveClaimStore(repo)`
(`internal/deskkit/claimstore.go`), from the roster — never by a caller and never by a flag.
The claim tool (`deskclaim-ref`) and `deskdispatch`'s `claim-acquire` step both ask it; the
storage surface every backend implements is `deskkit.ClaimStore`, the seven-method seam the
claim tool always drove, lifted into deskkit unchanged (same holder encoding, same 20 min /
120 min TTLs, same 0 / 5 / 6 exit codes, byte-identical `show` / `list` output). One
conformance table (`TestClaimStoreConformance`) runs every backend.

The roster keys (`~/.config/assay/roster.env`; strictly parsed):

| Key | Value |
|---|---|
| `ASSAY_CLAIM_STORE` | `file` or `service` — one value for the cell, or `owner/name=<store>` entries for a cell whose repos genuinely differ (a repo the per-repo form does not name is refused, not defaulted) |
| `ASSAY_USAGE_DIR` | optional one absolute local usage directory; defaults to `<state dir>/usage`; refuses Git worktrees including symlink targets |
| `ASSAY_CLAIM_DIR` | the `file` store's directory, one absolute path; default `<config home>/dispatch-claims` |
| `ASSAY_CLAIM_SINGLE_HOST` | `yes` — the declaration that this cell's repos are dispatched from this host only; any other value is refused |

The two valid values of `ASSAY_CLAIM_STORE` are `file` and `service`. **`forge-ref` is not a
valid value**: set explicitly it is refused like any unknown value, printing the two valid
ones. Resolution order:

1. A claim-store key that cannot be read (an unusable roster file) or does not parse →
   refused. An unreadable key is never treated as unset.
2. `ASSAY_CLAIM_STORE` set to a store this build ships → that store, or a refusal when its
   preconditions do not hold. It never moves on to another store.
3. `ASSAY_CLAIM_STORE` set to a valid store this build does not ship → the legacy forge-ref
   store, exactly as for an unset key, under a NOTICE naming the configured store and the
   release that ships it (amended 2026-10-13, medici-finance/assay#2753). In this release
   `file` and `service` both parse as valid and are not shipped yet, so an operator can set
   the key before upgrading and it takes effect on the upgrade. A build that does not ship a
   store cannot write a claim to it, so this never splits one repo's claims inside one
   build; across builds during an upgrade, the mixed-store refusal that ships with the
   `file` store is the guard. `ASSAY_CLAIM_SINGLE_HOST=yes` is accepted and has no effect
   while the store is unset or unshipped. A malformed value is still refused, never treated
   as unshipped.
4. `ASSAY_CLAIM_STORE` unset → the legacy forge-ref store (claims as refs on the forge,
   written under the dispatching role's credential), exactly as before, for one release
   window. Every run of `deskclaim-ref` and `deskdispatch` then prints the removal NOTICE:

```
NOTICE: ASSAY_CLAIM_STORE is unset, so dispatch claims use the legacy forge-ref store, which needs repository write; an unset ASSAY_CLAIM_STORE stops resolving in release N+1. ASSAY_CLAIM_STORE=file or ASSAY_CLAIM_STORE=service (with ASSAY_CLAIM_SINGLE_HOST=yes for file) may be set in the roster now: a build that does not ship the named store keeps using forge-ref, and the setting takes effect on upgrade to the release that ships it.
```

For a set but unshipped value the NOTICE instead reads, for `file`:

```
NOTICE: ASSAY_CLAIM_STORE=file is set, but this build does not ship the file store, so dispatch claims stay in the legacy forge-ref store, which needs repository write; ASSAY_CLAIM_STORE=file takes effect in the release that ships the file store.
```

The release it names is one constant, `deskkit.ClaimStoreLegacyRemovalRelease`; it reads
`N+1` until release N (the one that ships the `file` store and the serve mode) is cut, which
sets it to the concrete release. `deskclaim-ref` prints the NOTICE after the verb's own
output, so the first stderr line a dispatcher quotes is still the verb's.

Every refusal is exit 6 and names the store, what is missing and the remedy. In
`deskdispatch` it happens in the pre-claim precondition pass: before any child process,
before any worktree is cut and before any credential is minted. The role credential is
minted only when the resolved store needs one (the forge-ref store does). The step report
names the store:

```
deskdispatch: claim-acquire OK: <item> claimed in <repo> (claim key <key>) via deskclaim-ref, store forge-ref (legacy), authenticated by <source>
```

**The legacy script's scope.** A consumer repo's `tools/dispatch-claim.sh` speaks the
forge-ref store only. `deskdispatch` reaches it solely when the Go claim tool is not on
PATH, and it leaves with that store in release N+1: it is not ported to `file` or
`service`.

## `deskroster preflight` — the operating-envelope check

Roughly **one in five** of the verifier desk's open issues is not a finding about the work.
It is the desk discovering **its own operating envelope** mid-pass, three quarters of the way
through, and spending the rest of the pass writing an issue about itself:

| discovered mid-pass | issue |
|---|---|
| the App pem is in a directory the minter never searches — a fresh shell cannot mint once the ~1h token cache lapses | #794 |
| the installation lacks the scope the role's duty needs (PR comment), found at comment time | #571 |
| no permitted outward write transport at **landing** time — two briefs verified to a clean PASS, neither landable | #823 |
| weeks of commits under an email whose numeric prefix is the **App id** instead of the **bot USER id**, so nothing is account-linked | #638 |
| a sibling checkout a queued brief's rows need is simply not there | #679 |

```bash
deskroster preflight --role verifier [--root DIR] [--remote NAME] [--branch NAME] [--claimed-brief ID] [--verbose]
```

Five checks, run **before any work is claimed**. Each answers one of the states with a
**named remediation**:

| check | proves | refs |
|---|---|---|
| `token-mint-cold` | `desktoken <role>` succeeds in a **fresh process with a scrubbed environment** | #794 #567 |
| `app-scopes-vs-duties` | the installation's recorded grant covers `pull_requests:write`, `issues:write`, `contents:write`. On a **GitLab-forge** repo this GitHub-installation-grant read does not apply — a PAT records no per-mint permission sidecar — so it is **not-applicable** (confirm PAT scopes at the group's Access Tokens page); not-applicable does **not** redden the envelope and is not counted as checked-clean | #571 #655 #671 |
| `write-transport` | a **read-only** probe (`git push --dry-run`) of the role's landing path is permitted | #823 |
| `commit-identity` | the commit email's numeric prefix is the roster's **bot USER id**, not the App id | #638 |
| `sibling-checkouts` | the out-of-repo checkouts the **queued** briefs declare can be resolved — through the **configured roots** (`DESK_ROOTS` / topology), not a flat `../<repo>`; absent for an **unclaimed** brief is a **notice**, absent for the brief named by `--claimed-brief` is a **failure** | #679 #661 |

**Four properties are the whole point.**

1. **Three-state, zero value RED.** `checked-clean` / `checked-failed` / `could-not-check`,
   and the zero value of `CheckState` is `could-not-check`. A check that returns without
   looking cannot read green by omission — which is the exact class of bug the preflight
   exists to catch, so it must not contain one. A fourth state, **`not-applicable`**, is for
   a check that LOOKED and found it does not apply to this envelope on a forge/config axis it
   is authoritative about (the GitHub-grant `app-scopes-vs-duties` on a GitLab repo, #671): it
   permits the pass to proceed but is **never** counted as a verified `checked-clean` pass, so
   "green because inapplicable" cannot be read as "green because verified".
2. **A blocking preflight is `could-not-run` for the WHOLE pass.** Both `checked-failed` and
   `could-not-check` map to exit **6**: from the pass's point of view "the envelope is broken"
   and "we could not tell whether it is broken" are the same fact — the pass did not run. The
   desk prints **one** line and stops. It does not claim work, burn a pass, or file an issue
   about its own envelope; each failing check names the issue that already owns it. A
   `not-applicable` check does not block the pass and is surfaced on its own summary line.
3. **A probe rejection is a STOP.** Per AGENTS.md ("Scope rejections") a rejection is never
   retried under another identity, and this package supplies no way to. The write-transport
   probe is invoked **exactly once** (`TestPreflightProbeRejectionIsNotRetried`).
4. **Every check ships with a positive control.** `preflight_test.go` carries a red run for
   each of the five — a check with no proof it can fail is indistinguishable from a check
   that always passes.

`deskroster preflight --help` exits **0**; an unknown subcommand exits **5**. That pair is
the capability probe: a consumer answers "does this build have the verb?" in one call with
no output parsing.

There is **no `--skip-preflight` and no env silencer.** A desk that can switch its own
envelope check off has an envelope check only on the passes that would have been green.

Native verification runs the ACP process and its descendants inside a local OS
sandbox. It requires `/usr/bin/bwrap` with working user namespaces on Linux or
`/usr/bin/sandbox-exec` on macOS. The runner gets a fixed environment, local
toolchain, detached worktree and no external network access. Stage dependencies
in advance. Host credentials, external Git metadata and remote model services
are unavailable. A missing or unusable sandbox yields a blocked result. File
callbacks are read-only and rooted in the same worktree.

**Reference consumer.** `verifyloop plan` runs it at boot before the Awaiting queue is even
read (`cmd/verifyloop/preflight.go`). That file is what an adopting desk copies.

**`plan` fails safe on risk.** Any brief with `gate: human` OR any risk answer `yes`
(irreversible first) is bucketed under `awaiting-human / ROUTE-HUMAN`, never DISPATCH — decided
in two independent places (`TierPolicy` in `cmd/verifyloop/tier.go` routes it to `TierHuman`;
`classifyItem` in `cmd/verifyloop/queueclass.go` reads the brief's own gate/risk frontmatter, so
a fail-open in the tier policy cannot leak a risk-bearing brief into DISPATCH). A model MAY still
gather Evidence for such a brief — its member line reads `Evidence-only (never flip-eligible)` —
but never flips it; the Evidence-only lane in `Land` writes Evidence with no status flip and the
human's merge of the checkpoint PR is the flip.

**One outcome protocol for the writer and its readers**. The outcome words, the
row-result reduction and the record codec the verifier writes and the queue reads are defined once in
`statusgen/evaluation/outcome.go` (the codec in its subpackage `statusgen/evaluation/outcomerecord`);
`deskkit` keeps only the adapters. The writer's existing outcome-word checks are unchanged:
`--outcome-record` lands only a word the readers recognise (`verified`, `verify-fail`, `fail`,
`blocked`, `needs-context`, `needs_context`, ignoring case and surrounding space as the readers do), and
the verified-closure guard and the sidecar gate count `Verified` or ` verified ` as a pass. What is new is
that a `verified` record that holds or fails rows is refused at the writer. The record layout, the
numeric exit codes and the wake-receipt schema are unchanged.

**`plan` does not re-run an unchanged failure — wake receipts** (`verify-wake-v1`;
`docs/streams/example-stream/verify-wake-v1.md`). A `verify-fail`/`blocked` verifier run lands a
WAKE RECEIPT on the verify-outcome record: since #882, one NEW file per outcome under
`docs/streams/verify-outcomes/<stream>/` (`deskevidence --outcome-record`), unioned with any
legacy appended line still present from before the migration — the inputs it observed, the blocker
class, and the checkable condition that must change before re-running is worth a slot. On the next
`plan`, `classifyItem` reads the evaluated state (`deskkit.WakeReceipt.EvaluateWake`, computed at
scan time in `briefscan.go` against an already-authorized, offline, probe-free reader): a complete
unchanged receipt is a visible **`wait`** bucket (naming its blocker + next actor), excluded from
dispatch; a changed relevant input / Verify definition / completed action wakes it (a tool-version
change on its own holds, #2310 — the tool alone does not move a blocker; so does a source-only
change behind an open, unanswered environment, check-definition or human-action blocker,
`docs/verify-wake.md`); an
unreadable declared input is **could-not-check**, never rounded up to unchanged; a legacy or
incomplete receipt stays dispatchable for one classification pass. A partial hold dispatches the
newly-runnable rows while recording the held rows as explicitly unrun, and no partial result flips
the brief — a receipt is scheduling evidence only, never a grant of `verified`/`done`.

**A failed verification owes a durable REPAIR OBLIGATION — the OTHER half** (`repair-obligation-v1`;
`docs/streams/example-stream/repair-obligation-v1.md`). Where a wake receipt records WHY a failed
verification should not simply re-run, a repair obligation is the durable worker WORK it owes:
`verifyloop`'s `Land` creates/reconciles a versioned marker in the sibling
`docs/streams/repair-obligations.jsonl` projection (`cmd/verifyloop/repair.go`; the SAFE dry-run sink
is the default, the real filing sink is the human-gated cutover), keyed by (repo, brief, source
receipt, failing rows) so a duplicate delivery or a lost acknowledgement reconciles to the SAME
obligation via `deskkit.ReconcileObligations`. `fanoutloop` reads the reconciled obligations across
the configured roots and surfaces the ASSIGNABLE ones (actionable, unresolved, awaiting-assignment or
dead-lease; a log line it cannot read is exit 6, never a skipped repair) in its **rework lane** (`cmd/fanoutloop/repair.go`), the item keyed by the IMMUTABLE
obligation id so a replacement worker resumes the SAME obligation after a dead lease. The
load-bearing invariant (`deskkit.RepairObligation.Resolve`): worker completion, issue closure and a
merge ALONE never resolve an implementation obligation — a merge WAKES independent reverification, and
only a valid INDEPENDENT pass at the repaired revision (not the worker that produced the repair, not a
stale revision) resolves it. A merged original deliverable PR is immutable history, so the repair
opens a fresh follow-up branch (`RequiresFollowUpBranch`/`FollowUpBranch`).

### Tier→runner config — the `ASSAY_RUNNER_*` table

Native verification requires an offline ACP executable with its dependencies
already installed inside the allowed runtime or worktree. Package downloads
and remote inference are unavailable. A detached tree has no access to its
backing Git metadata, so the runner must be able to work from the files alone.
This requirement applies to verifyloop. Each dispatchable `Tier` (`local`, `cheap`, `session`) maps
to a pinned runner. `TierHuman` is **non-dispatchable** (it routes via `Land`) and has no entry.
This is the first real home for dual-track runner selection (Claude / Codex / Gemini) — a new
runner is a config row, not a code change (`cmd/verifyloop/runnertable.go`, spec §4.3).

The namespace is **`ASSAY_*` only** — this is generic methodology config, never product-deploy
config (the `config-namespace-split` ruling: product values must not wear the `ASSAY_` prefix,
and this table must not read product keys).

Two config forms; set one:

| Key | Shape | Notes |
|---|---|---|
| `ASSAY_RUNNER_TABLE` | path to a JSON file `{"local": {…}, "cheap": {…}, "session": {…}}` | authoritative when set; per-tier keys ignored |
| `ASSAY_RUNNER_LOCAL` / `ASSAY_RUNNER_CHEAP` / `ASSAY_RUNNER_SESSION` | one JSON entry each | used when `ASSAY_RUNNER_TABLE` is unset |

Each **entry** is a JSON object. This example assumes a self-contained
executable installed separately at the given path.

```json
{ "cmd": ["/opt/desk-tools/bin/offline-acp"], "model": "local-model", "pin": "0.4.1" }
```

- `cmd` (**required**) — the ACP agent argv the engine spawns.
- `model` — the model the runner runs (recorded in the derived `RunnerID`).
- `pin` (**required**) — the runner **version pin**. `RunnerID` is derived from the resolved row
  (`acp:<tier>:<cmd>@<pin>#<model>`) and stamped on every `Result` — attribution the engine
  knows at spawn, not a worker self-report.
- `isolate` — optional; defaults to `true`. An explicit `false` is a **config error** (see below).

**Fail-closed rules** (every violation refuses, deskkit exit **5**; the whole boot pass stops):

1. **Mandatory pinning** — an entry with no `pin` is a config error, same posture as the repo's
   `.assay-versions` pins: the ACP adapter ecosystem renames and releases fast, so an unpinned
   runner is a moving target (spec §7.3).
2. **Unknown / non-dispatchable tier** — a key that is not `local`/`cheap`/`session` refuses (a
   `human` entry is a config error — `TierHuman` is never dispatched).
3. **The C floor** (HP/03 ruling `#1126`) — a runner that cannot **isolate** the implementer
   **REFUSES** the work; it never silently degrades to a shared checkout. `isolate: false` is a
   config error, not an accepted-but-degraded entry. Only *convenience* capability gaps may
   degrade-with-statement — never isolation.
4. **Reachable-but-unconfigured tier** — at boot, the table is validated against the tiers the
   loop's `TierPolicy` can actually emit (`local` always; `session` only when the middle-rung
   flag is on). A reachable tier with no runner is a **startup** error, not a dispatch-time
   surprise (`cmd/verifyloop/preflight.go`).

With **no** `ASSAY_RUNNER_*` key present the loop stays on its legacy single-value
path and this validation is a no-op — additive-and-inert-by-default.

### Where the App credentials live — the #794 ruling

`desktoken`, `deskpost` and `deskevidence` resolve the role pem and `apps.env` — and, for
`desktoken`, the token cache — across an **App-credential search path**, not a fixed
directory:

```
$ASSAY_CONFIG_HOME   (when set — prepended, never replacing)
~/.config/assay      (the shipped default)
```

The key is **read** from the first directory that has it; a new token cache is **written** to
the **head** of the path — so one setting satisfies #794's closing requirement that the
key-lookup dir, the cache dir, the `apps.env` dir and the provisioning dir be the same one.

**Why a knob and not a hardcoded second directory.** This repo's App-provisioning walkthrough
(`docs/github-apps-setup.md`) provisions into a *deployment-specific* directory. That
directory is a product **value**, and a generic tool must not compile one into its resolution
logic — the same rule that keeps product config out of the `ASSAY_` namespace. So the tool
ships the **mechanism** and the deployment supplies the **policy**, exactly as
`ASSAY_RELEASE_REPO` and `ASSAY_WRITEGUARD_CALLOUT` do. Unset is a *complete* configuration,
not a degraded one.

**The tooling settled it, not the argument.** #794 asks for the house directory to be named
in the tool. `leaksweep run --tree` refuses: the literal path is a registered house-local
token and `cmd/desktoken/desktoken.go` ships in the publication tree, so a build carrying it
fails the tree sweep (observed on this brief's own first CI run). Both constraints are
satisfiable at once, which is what the tool does: the **mechanism** is the search path, the
**value** is the deployment's, and the **refusal** names every directory searched, the knob
that adds one, and the withheld walkthrough that records where this deployment provisions.
#794's symptom was a bare `private key not found at <one path>` that named none of the three,
so a fresh-shell mint failure read as a broken tool.

**Scope.** The knob governs the **App-credential plane only** — pem, `apps.env`, token cache.
It deliberately does **not** move `roster.env`. The roster is the trust surface and it fails
**closed**: pointing the whole config home at a directory with no `roster.env` would take the
trust roster down fleet-wide, which is precisely what a bad roster key did once already
(#819).

**Grant sidecar.** A mint also writes `<token-cache>.perms` (0600), the permission map
GitHub returned. The grant is observable *only* in the access-token response, so the minter is
the only component that can record it; `app-scopes-vs-duties` reads it rather than
re-implementing JWT signing to ask GitHub the same question twice. A missing sidecar is
`could-not-check`, never a pass.

## opmetrics — the operator-layer collector

`cmd/opmetrics` measures the **human at the top of the loop**: how much of his message
traffic is plumbing rather than decision. Every other tool here measures the machinery;
this one measures whether the machinery still needs a person as a message bus. It emits
one file per day:

```
<root>/docs/reports/daily/<date>/opmetrics.json
```

```bash
opmetrics --root . --date 2026-07-22 --gh-fixture /tmp/opm-gh.json --trend 7
```

### It reads a person. Here is the line it does not cross.

The inputs are private session transcripts (`~/.claude/projects/**/*.jsonl`), roster
beacons, and dispatch claims. The output is **aggregates only** — counts, ratios,
percentiles, and fixed status codes. It carries no message text, no prompt excerpt, no
file path taken from a transcript, no session id, no branch name, no PR title, no
person's name. Three independent mechanisms hold that line, because one would be a
single point of failure:

| Instrument | What it proves | Where |
|-----------|----------------|-------|
| **Type allowlist** | The `Report` type has no string-typed leaf outside a pinned list of 17 paths. Adding a free string field fails the suite before it can ever run against a real transcript. | `TestLeakEmitStringFieldsAreAllowlisted` |
| **Closed vocabulary** | Every string in the EMITTED json is a fixed literal, a `status`/`reason`/`unmeasured` enum value, or a date. | `TestLeakEmittedStringValuesAreEnumerated` |
| **Sentinel + fragment sweep** | A sentinel planted in a fixture transcript, and every ≥12-character substring of every fixture message, is absent from the artifact — and a **control** test plants a leak to prove the scanner still detects one. | `TestLeakNoTranscriptContentReachesTheArtifact`, `TestLeakScannerSeesPlantedLeak` |

A `reason` is a machine CODE, never a sentence — sentences are where paths leak
(`cannot read <home>/.claude/…` is a home-directory disclosure committed to a
repo). Human-readable detail goes to stderr, which nobody commits.

**Read-only against its inputs**, measured rather than promised:
`TestLeakTranscriptsAreNeverModified` hashes the fixture transcript tree and the
desk-tools state tree before and after a full emit and fails on any difference.

**No test touches the real home directory.** Every test sets `HOME` to a temp dir and
passes `--transcripts` / `--desk-tools` / `--gh-fixture` at fixture paths. The
production defaults are asserted only for their SHAPE, under an isolated `HOME`.

### Where it runs

On the **operator's machine**, not in CI. None of its inputs exist on the runners, so
`#766`'s "run by the daily harvest" is wrong as written: the day-file rides into
`docs/reports/daily/` **alongside** the harvest, not via it. Wiring the local schedule
is out of scope here — the one-line invocation above is the deliverable.

### Flags

| Flag | Meaning |
|------|---------|
| `--root DIR` | repo root the day-file is written under (required unless `--stdout`) |
| `--date YYYY-MM-DD` | the day to report (default: today) |
| `--transcripts DIR` | session transcripts — **repeatable**; default is **every `~/.claude*/projects`** that exists (the operator runs several Claude profiles). A session synced across profiles is counted once (dedup by session id). A named root that does not exist is skipped with a stderr NOTICE; **zero** readable roots is `could-not-check`, never zero messages |
| `--desk-tools DIR` | state dir holding `roster/` and `claims/` (default `~/.config/assay`, i.e. `deskkit.StateDir()` — **not** the pre-migration `~/.claude/desk-tools/`) |
| `--gh-fixture FILE` / `--gh-json FILE` | gh export of merged PRs (see below). Omitted → the gh-derived blocks report `could-not-check`, never `0` |
| `--trend N` | also compare against the `N` prior day-files under `--root` |
| `--now RFC3339` | the instant staleness is measured from; makes zombie detection deterministic |
| `--tz LOCATION` | IANA zone the day boundary is measured in (default: local). Pin it whenever the answer must be machine-independent |
| `--stdout` | print the JSON instead of writing the day-file (a pure read — creates nothing) |

**opmetrics does not call `gh` itself.** A collector that shells out is one whose tests
either hit the network or exercise a different path than production. It is instead a
pure function of files; the operator's routine produces the export:

```bash
gh pr list --repo <owner>/<repo> --state merged --limit 200 \
   --search "merged:2026-07-22" \
   --json number,createdAt,mergedAt,labels > /tmp/opm-gh.json
```

Optional `readyAt` / `decisionRequestedAt` fields are honoured when a richer (GraphQL
timeline) export supplies them.

### The day-file schema (`opmetrics/2`)

Consumed by the downstream operator metrics. Every numeric field is a **nullable
pointer**: `null` means *not computed*, and the sibling `status`/`reason` say why.
`0` always means a real zero.

`opmetrics/2` is **additive** over `opmetrics/1`: every v1 key is unchanged and
still present, so a v1 reader keeps working. The one new block is
`operator.attention_families` — the v2 attention-class breakdown (see
[the attention classes](#the-attention-classes-v2) below).

```jsonc
{
  "schema": "opmetrics/2",
  "date": "2026-07-22",
  "generatedAt": "2026-07-22T15:00:00Z",
  "classifierVersion": "opmetrics-relay/2",   // see "the ruler" below
  "relay_ratio": 0.5,                          // headline mirror of operator.relay_ratio

  "operator": {
    "status": "ok",                            // ok | could-not-check
    "reason": "",                              // machine code, "" when ok
    "messages_total": 15,                      // operator turns on the day
    "messages_classified": 14,                 // total minus content-free turns
    "relay_messages": 7,
    "substantive_messages": 7,
    "empty_messages": 1,                       // image-only/whitespace; OUT of the denominator
    "relay_ratio": 0.5,                        // relay / classified
    "relay_families": { "sync": 1, "state_echo": 1, "poke": 2, "lookup": 2, "duplicate": 1 },
    // v2: the attention-class axis — counts of WHICH KIND of operator load each
    // non-empty turn is. The eight counts sum to messages_classified.
    "attention_families": { "route": 0, "status": 2, "toil": 0, "correction": 3, "decision": 0, "idea": 0, "ack": 2, "other": 7 },
    "transcript_files": 2,
    "unparseable_lines": 1                     // a half-read transcript must not read as a quiet day
  },

  "intervention": {
    "status": "ok",
    "operator_messages": 15,
    "merged_prs": 5,
    "messages_per_merged_pr": 3
  },

  "decision_latency": {
    "status": "ok",
    "samples": 5,
    "p50_minutes": 120,
    "p90_minutes": 1440,
    "basis": { "ready_flip": 2, "decision_request": 1, "created_at": 2 }
  },

  "session_hygiene": {
    "status": "ok",
    "sessions_observed": 2,
    "sessions_over_24h": 1,
    "roster_beacons": 5,
    "zombie_agents": 2,                        // beacon >60 min stale AND holding open work
    "claims_filed": 2,                         // dispatch claims timestamped on the day
    "claims_open": 3,
    "sessions_active": 2,                      // distinct claim owners
    "unparseable_files": 2
  },

  "correction_recurrence": {
    "status": "ok",
    "corrective_messages": 3,
    "recurrence_candidates": 1                 // CANDIDATES — a prompt to look, not a finding
  },

  // Read by statusgen's autonomy ladder (rung 3). Population: main-session
  // Agent/Task dispatches on the day, each attributed to the origin of the prompt
  // record that started its turn (see "the dispatch split" below).
  "dispatch": {
    "status": "ok",                            // could-not-check: transcripts blind, or
                                               // dispatch-origin-unrecorded (both sides null)
    "total_dispatches": 9,
    "loop_initiated": 4,                       // scheduled | peer | task_notification | auto_continuation
    "operator_initiated": 2,                   // human
    "unattributed": 3                          // sdk, or no origin stamp; never folded into a side
  },

  // Read by the ladder's rung 4. Population: subagent RUNS (sidechain records grouped
  // by session + agent) whose first record is on the day. All four counts share it.
  "token_efficiency": {
    "status": "ok",
    "reason": "",                              // the gh reason when merged_prs is null
    "subagent_tokens": 3255,                   // input + output + cache-creation + cache-read, per message id once
    "merged_prs": 5,                           // same source as intervention.merged_prs
    "noop_dispatches": 2,                      // runs whose report OPENS as a no-op (heuristic)
    "total_dispatches": 4,                     // the run count
    "reports_unread": 1,                       // runs with no report text to classify
    "noop_classifier": "opmetrics-noop/1"      // the no-op ruler's version
  },

  "unmeasured": ["prompt-blockage", "operator-think-time"],

  "trend": {                                   // present only with --trend N
    "status": "ok",                            // ok | no-prior-data
    "window_days": 7,
    "prior_files_found": 2,
    "prior_files_other_classifier": 1,         // EXCLUDED from the mean — see below
    "relay_ratio": { "prior_mean": 0.5, "delta": 0 },
    "messages_per_merged_pr": { "prior_mean": 3, "delta": 0 }
  }
}
```

`reason` codes: `transcripts-unreadable` · `no-transcript-files` ·
`no-operator-messages` · `gh-json-not-supplied` · `gh-json-unreadable` ·
`no-merged-prs` · `no-latency-samples` · `roster-dir-unreadable` ·
`claims-dir-unreadable` · `no-prior-day-files` · `dispatch-origin-unrecorded`.

### The dispatch split and the no-op count

The `dispatch` and `token_efficiency` blocks were added inside `opmetrics/2` without a
schema bump: both are new top-level keys, no existing key changed, and a reader that
predates them sees them absent and reports the ladder rungs unmeasured, as before.

- **Origin is read, never guessed.** The harness stamps each prompt record with
  `turnOrigin` (or `origin.kind`). `human` is operator; `scheduled`, `peer`,
  `task_notification` and `auto_continuation` are loop; anything else is
  unattributed. A tool result does not start a turn and does not change the origin.
- **No-op is a versioned heuristic.** A run counts as a no-op when its final report
  (its handback message, else its last assistant text) opens with a closed phrase
  list such as "already merged", "nothing to do" or "no changes needed", optionally
  after a short subject ("This dispatch was a no-op."). The match is anchored to the
  start of the opening line, found by skipping leading heading, emphasised-label and
  rule lines and stripping a leading `**Label:**` and list or quote markers. The same
  phrase later in the report ("the helper already exists so I reused it") does not
  count. Change the list or the skipped line shapes only with a bump to
  `noop_classifier`.
- **Blind is all-null.** When the transcripts cannot be read, both blocks are
  could-not-check and every count in them is null, `merged_prs` included.
- **What leaves the file is a count.** No prompt, report, agent id or tool input is
  emitted; `TestLeakEmittedKeysAreAllowlisted` pins the full key list.

### `classifierVersion` — the ruler, versioned

Relay-vs-substantive is a **judgement encoded in code**, so a trend line can move for
two unrelated reasons: the operator's behaviour changed, or the ruler changed. Only the
version tells them apart. Every day-file carries it, and `--trend` **excludes** prior
day-files written by a different classifier from the mean, reporting how many it
excluded (`prior_files_other_classifier`). Every heuristic lives in one file
(`cmd/opmetrics/classify.go`); changing any rule requires bumping the constant in the
same commit, which `TestClassifierVersionIsPinnedToItsScore` enforces.

<a id="the-attention-classes-v2"></a>
### The attention classes (v2)

`opmetrics-relay/2` adds a **second, additive label axis** over the same messages,
emitted as counts under `operator.attention_families`. Where the relay axis asks
*did this turn carry a decision or plumbing?*, the attention axis asks **which kind of
operator load** a turn is — the vocabulary the operator-load targets are stated in:

| Family | What it marks |
|--------|---------------|
| `route` | hand-carrying a message between windows — "tell/ask/find/ping `<desk>`", "wrong window" |
| `status` | pulling state an agent could have surfaced — "where are we", "what's the status of", "is it done" |
| `toil` | asking to be walked through mechanics a routine owns — "walk me through", "give me the command" |
| `correction` | a behavioural correction (the corrective-cue rule, promoted to a family) |
| `decision` | ratify / approve / pick-an-option — "go with option 2", "ratify the release", "approve it" |
| `idea` | a research / compare / evaluate ask — "investigate", "compare", "evaluate" |
| `ack` | a bare acknowledgement (≤3 words) — "ok", "continue", "ship it" |
| `other` | the substantive / uncued default |

First match wins; the length ceiling (`relayMaxWords`) applies to `route`/`status`/`toil`
for the same reason it applies to the relay cues — a long message that merely *mentions*
a routing or status phrase is a decision that mentions plumbing, so it falls to `other`,
preserving the under-count direction. The **relay axis and its families are UNCHANGED**,
so the relay-ratio trend line is unbroken; the eight attention counts sum to
`messages_classified` (every non-empty turn carries exactly one).

### What it can and cannot measure

The classifier is scored against a hand-labelled corpus
(`cmd/opmetrics/testdata/labelled/corpus.json`, 54 messages), not asserted. The relay
axis is unchanged at the `/2` bump, so its precision and recall are identical to `/1`:

| `opmetrics-relay/2` | measured |
|---------------------|----------|
| accuracy | **0.9074** (49/54) |
| relay precision | **0.9286** (tp 26, fp 2) |
| relay recall | **0.8966** (fn 3) |

The **attention axis** is pinned separately: every corpus entry carries a `family`
ground-truth label and `TestAttentionFamilies` requires the classifier to agree with all
of them, plus one exemplar per family and a false-positive corpus of ordinary
substantive messages that must all land `other`. A rule change that moves any assignment
fails until the corpus is re-labelled **and** `ClassifierVersion` is bumped.

**The failure direction is deliberate and asserted.** Missed relays (3) outnumber
invented ones (2), because a long message is classified substantive even when it
contains a relay cue. So **the emitted relay ratio is a FLOOR** — the operator is doing
at least that much plumbing, probably more. For a diagnostic that must never become a
scorecard, erring toward flattering the subject is the safe direction; the opposite
error would manufacture evidence against a person. `TestClassifierAccuracy…` fails if
that direction ever inverts, naming the README as equally in need of correction.

Deliberately **not** measured, and listed in `unmeasured` rather than faked:
`prompt-blockage` (transcripts do not reliably record permission-prompt wait spans) and
`operator-think-time`. Correction recurrence is reported as **candidates** — the
heuristic cannot separate "the same rule twice" from "two rules sharing vocabulary".

### Three states, everywhere

A block whose inputs could not be read reports `status: "could-not-check"` with a reason
code and leaves its numbers `null`. It never reports `0`. Zero relays and a blind
collector are different facts: an empty transcript tree and a mis-pointed `--transcripts`
look identical from the inside, and collapsing them is how a broken collector reads as a
perfect day. The same rule applies to the trend block, whose "nothing to compare against"
is `no-prior-data`, never a delta of `0` (which would read as *steady*).

## Monitors — the paced pollers (`inbound-monitor.sh`, `pr-monitor.sh`)

Two durable, stateful pollers ship in the plugin tree for a desk window to arm behind the
harness `Monitor` tool: `inbound-monitor.sh` watches every repo's open issues and
`pr-monitor.sh` watches every repo's open PRs (head sha, draft state, state, merge state).
Both resolve the same repo set (args, `./.assay/repos.txt`, or the origin remote), keep a
per-repo baseline so a repo's first sight SEEDS silently, read each repo under its own per-repo
role token minted inside the poll (`desktoken <role> --repo <slug>`, the role resolved from
`$DESK_LOOP`; `inbound-monitor.sh --token-file OWNER=PATH` outranks the mint for that owner) —
never the ambient `gh` login and never an inherited `GH_TOKEN`; a repo whose mint fails is
`MONITOR-DEGRADED` (could-not-check, exit 2), not an empty result — and RETAIN a repo's baseline on any read
they cannot trust rather than go silently blind — a failed read, or a page that comes back at
the explicit `--limit` (truncated: `gh` gives no truncation signal, so an at-limit read is a
moving window, not ground truth). When GitHub refuses a GraphQL request with HTTP 200 and only a
message, `gh pr list` prints an empty list, or only the pages it already had, and exits 0. So
`pr-monitor.sh` confirms a list that is empty or ends on a full page of 100 with one more request,
the count of open PRs; a count that fails or differs is a failed read. Neither script writes to the forge or stores a credential (a minted token file is read in place).

**The pacing contract** is the same for both scripts, so a wide repo set cannot become the
tight-loop poll that trips the forge's secondary rate limit:

| Knob | Effect | Applies to |
|---|---|---|
| `ASSAY_MONITOR_PACE_SECONDS` | seconds slept between consecutive per-repo reads — default **2**; `0` disables the sleep (used by the test suites for speed). It is slept *between* reads only: never before the first read, and never around a repo that makes no call. | both scripts |
| `ASSAY_MONITOR_MAX_REPOS_PER_CYCLE` | maximum repos a single cycle reads — default **0** = all. Above 0, the cycle reads that many repos and carries a cursor in the state dir so the next run resumes where this one stopped, sweeping a large set across cycles instead of in one burst. | `pr-monitor.sh` |
| — (no knob; automatic) | a `gh` exit carrying the secondary-rate-limit signature (a 403 whose stderr names `secondary rate limit`, or a 429) marks every remaining repo `MONITOR-DEGRADED: <slug> rate-limited, skipped` and ends the cycle with no further `gh` call — one tripped limit is never compounded by the reads behind it. | both scripts |

The pace and cap in force are echoed on the `MONITOR-ARMED` line so a transcript records what
was set. Each script's `.test.sh` runs hermetically against a stubbed `gh` on `PATH`; no test
touches the network.

### Lists kept on this machine

On GitHub, `deskmonitor inbound` and `deskread` (`issues`, `changes`, `issue-list --label`) keep the
lists they read, under `kept-lists/` in the desk state directory (files that only their owner can
read). They hold titles, and for changes the text too. A read asks for what was updated since the last
one. It uses the kept list only when the forge's answer to that same read confirms it: the same
repository by its id, as many items as the forge counts, and the same names of labels, accounts and
forks. Otherwise it reads the whole list again, and when that does not add up either, or anything
fails, it makes the plain read and gives that answer or that error. The whole list is walked again
every 12 hours in any case.

**Who shares.** A list is kept per App, installation and granted permissions. Two callers that differ
in any never see each other's; a token whose grant is not recorded beside it shares with nobody. Only a
digest of either is stored.

**When a list goes.** Every command that resolves a repository's backend removes the files that nobody
has used for 7 days, of every repository, whatever it reads itself. When the forge answers a read of
the repository or of its lists with 403 or 404, all that this caller keeps of it is removed at once. A
404 about one issue that the caller asked for removes nothing. One that a list needed to name
the author of an item removes that caller's lists too; they are read again.

**What it costs.** A repeat is one request, up to 5,000 different names of accounts, labels and forks
in a list; with more, the list is not kept, which is tried once in 12 hours. Where more was updated in the last 20 minutes than one
request brings (100 issues or 25 changes), it is one for every such page and one more. The first read,
and one after a name changed, takes one or two requests more than the plain read. When the forge says
that a limit is used up, nothing more is sent, but for the open issues when only the points for GraphQL
are used up: their plain read is REST, which has a quota of its own. In an outage of GraphQL a read of
issues sends one request more than the plain read, and so does a first read of changes.

`deskread label-events` for three or more issues keeps the histories in the same place. It reads an
issue again when its update time or its last label event has moved, and when an account, an app or a
label in the history is not certainly still called what it was. Comments, reviews, edits and trust
data are never kept. Deleting `kept-lists/` is always safe: the next read takes longer. GitLab
repositories, and jobs that read with a workflow token, keep nothing.

**How stale an answer can be.** Each read goes back 20 minutes before the newest update that the last
one saw, for updates that the forge serves late. An update that it serves later than that can be
missing from a kept list if it leaves the count as it is (a label, a title), or if the list is one of
changes with more than the 500 that are given out. It stays missing until the item is updated again or
the list is walked whole, so for up to 12 hours. For the readers that decide something:

| Reader | What it uses | How stale |
|---|---|---|
| `statusgen`: open issues with their labels, questions to a person (`needs-decision`), sign-off cards | `deskread ... --live` | nothing kept |
| `statusgen`: who put a trust label on, and who took it off | kept histories, each confirmed up to its last label event by that read | nothing older than the forge's answer |
| `statusgen`: lists of changes, and of bugs for its reports | kept lists | up to 12 hours, for a late update only |
| `scanloop`: the trust gate (author and thread) | the forge, in every pass | nothing kept |
| `scanloop` and `deskmonitor inbound`: which issues are new or updated | the kept list | a late update is reported up to 12 hours late; a late new issue changes the count, so the list is walked |

`deskread --live` reads every list and history from the forge and leaves what is kept alone. A caller
that decides by a label in a list what is dispatched or trusted must use it.

## Handoff coverage

Every point where one desk role hands work to another is a place two racers can both act. The
table below is the handoff map, marking which handoffs are guarded by a claim today and which
are still **UNCLAIMED** — a visible gap is the point (adversarial-review PF-4). The "nine" is
a rhetorical count from that review, **reconstructed** here; treat the rows, not the total, as
the record.

| # | Handoff (from→to) | Lock | Owner |
|---|---|---|---|
| 1 | Board Next-up → worker (brief dispatch) | CLAIMED (deskclaim/loopengine) | the-desk, worker-desk |
| 2 | Issue → worker (issue-lane dispatch) | CLAIMED (same primitive) | intake-desk |
| 3 | Worker → PR (branch-as-claim) | CLAIMED (#146 closed: skill docs call `deskclaim`) | intake/fanout |
| 4 | Inbound event → routing action | UNCLAIMED (#129) | intake-desk vs the-desk |
| 5 | Review pass → new issue (filing) | PARTIAL — review-desk's own dual-track race closed (#157: hold-until-both-tracks + union-dedup + `deskfile` compose); #156's fan-out-to-two-workers mechanism (intake-desk claims lock) tracked separately, still OPEN | review-desk |
| 6 | PR → reviewer lanes (review dispatch) | PARTIAL (resume-worker only) | review-desk |
| 7 | Reviewer verdict → ready-flip/merge | UNCLAIMED (human-gated) | review-desk |
| 8 | Merged/Awaiting brief → verify dispatch | CLAIMED (loopengine/verifyloop) | verify-desk |
| 9 | Merged PR → issue closure | UNCLAIMED (#158) — BLOCKED on deskclose #282 | intake-desk |

#696 delivered the primitive + CLI covering **dispatch / issue / branch**
(rows 1-3) and kept **verify dispatch** (row 8) on the same lock. The immediate follow-up —
swapping the desk skills' bash `(set -C; … > "$f")` idiom for `deskclaim acquire` in
`worker-desk` and `intake-desk` (`.claude/skills/` and `plugins/assay/skills/`) — is what
closes #146 end to end: the primitive alone did not help until the skill docs actually called
it instead of the shell idiom the writeguard hook blocks. **Routing, filing, and closing**
(rows 4, 5, 9) remain the next adopters: closing waits on `deskclose` (#282), and filing
composes with `deskfile` (#283).

### Local audit receipts and write accounting

Successful scan overrides emit `result: local`, from both writers (the standalone
override and the outbound-write seam). They retain their surface digest,
reason and identity, but consume no outward-write capacity and cannot reset a
failure breaker. Readers treat `scan_override` / `ok` receipts written before this change
(by either writer) the same way without rewriting the ledger. Unknown event/results still charge.

`deskpr` records failures before a potentially mutating remote call as `unwritten`.
Once a push, edit or label write has been attempted, an uncertain failure remains
`unverifiable` and consumes capacity because the write may have reached the remote.

### PR creation budget

`deskpr create` admits at most 20 new-PR attempts that succeeded or may have
reached the remote per repository per rolling hour. `update` and `edit` do not
consume that counter. All three still share the aggregate 100-write/hour limit,
and updates/edits retain their per-PR budgets. Existing-PR no-ops do not consume
creation capacity. Missing or unknown legacy audit verbs count conservatively.

## Activation discovery snapshots

`DiscoverManifests` remains the reference full enumerator and YAML parser;
`ComputeActivation` remains the activation evaluator. `VerbActivationRefusal` uses
one process-local discovery slot in `internal/deskkit/activationindex.go`. Every
`CheckVerbActivation` consumer inherits that owner. Configuration, trust and provider
requirements are evaluated again on every call, including direct lower API calls.
The slot contains no activation decision and grants no permission.

Reuse validates the root spelling and filesystem identity, derivation revision,
complete current membership and every readable manifest byte, plus the stored
payload checksum/revision. Reference enumeration and validation share the same
membership traversal: `.git` is excluded, nested checkouts carrying a `.git` file
or directory are excluded and diagnosed, and ignored/untracked paths are included.
That traversal (`internal/deskkit/activationwalk.go`) opens and lists every directory
on every call and remembers nothing between calls. It lists several directories at once
and looks a directory's `.git` up only where the listing shows an entry that could be one; any
tree it cannot list completely is walked again by the plain serial form, whose errors
are the ones reported. A hit still traverses the entire tree and reads/hashes every manifest. It saves
YAML parsing, sorting and duplicate derivation only. HEAD, directory mtimes, TTLs
and the previously read file list are insufficient evidence of membership.

The slot is serialized under a mutex and limited to one root and 1 MiB of
payload/source input. A cold call returns the canonical reference observation and
may retain a complete immutable **candidate** captured from the exact bytes it parsed.
Retaining a candidate is not accepting a hit. The independent full membership/byte
validation is mandatory immediately before **every** reused return, including the
candidate's first attempted reuse. A miss does not pay a second traversal merely
to retain a candidate; no production entrypoint currently reaches a second call.
There is no cross-process startup saving claim.

A reference read failure marks the capture nonreusable, even though the reference
still returns its existing unreadable diagnostic. Thus deleting an unreadable path
cannot turn its incomplete digest into a hit carrying an obsolete diagnostic.
An edit during capture or before first reuse must pass the independent validation;
otherwise the candidate is evicted and new reference discovery supplies the result.
This moves validation to the single choke point before reused output, preserving
its safety property rather than accepting unvalidated captured data.

Readers decode fresh values so callers cannot mutate the slot. Candidate retention
additionally compares the complete round-tripped parsed value with the reference
value. JSON cannot preserve arbitrary bytes in YAML `!!binary` strings or filesystem
names: any lossy round trip declines reuse and retains exact reference behavior,
including inactive refusals and diagnostics. Missing, unreadable, oversized,
corrupt, unsupported or changed inputs fall back to the reference; they never accept
a partial cached list. The original
reference's error/skip policy remains authoritative. No persistent file, watcher,
service, CLI flag or new dependency is added. This deliberately does **not** offer
a cross-process startup cache: portable filesystem metadata cannot qualify such a
shortcut for arbitrary dirty/ignored inputs. Concurrent source edits have the
same non-atomic observation limitation as fresh reference enumeration.

`TestCompiledStartupDiscoveryWorkload` builds the actual `deskboard`,
`deskdispatch` and `desktoken` packages. An observer-only build counts reference
traversal, validation traversal, reads and parses, including pre-recorder startup;
separate ordinary builds measure external elapsed time. Fixtures use isolated
homes, 4/256 ordinary directories and one manifest; the execution ends at a
synthetic missing-provider refusal without reaching credentials or the forge.
Each telemetry setting has six samples with fresh homes and six with a reused
home; OS/filesystem caches are uncontrolled. Reported p50 is the lower median
and p95 the maximum of six samples. These are startup/refusal switch costs, not
recorder-write overhead or a successful operation benchmark. The matched successful
hotpath and v3 attribution belong to desktools-v2/62.

Board and dispatch help/version keep their execution-only activation ownership.
Token still checks activation before parsing; its help/version migration belongs
to desktools-v2/33. The compiled test asserts these current boundaries and catches
a planted scan before the parser/recorder. Run the reproducible production-owner
negative controls from `tools/desk` with
`python3 internal/deskkit/testdata/activation_mutations.py`. Each mutant must fail
its named behavior test, not merely fail to compile; the script restores source.

Observed 20 October 2026 at source `30197bda7` (before the lossless-admission
correction), with Go 1.27.2, darwin/arm64, six ordinary-build
samples per cell (milliseconds, p50/p95). “Fresh” and “reused” refer to isolated
home state, **not** a cold disk or a reusable snapshot across processes:

| Command | Ordinary dirs | Fresh home, telemetry off | Reused home, off | Fresh home, on | Reused home, on |
|---|---:|---:|---:|---:|---:|
| deskboard | 4 | 14.71 / 259.22 | 14.07 / 15.54 | 14.30 / 14.78 | 13.30 / 14.30 |
| deskboard | 256 | 49.92 / 83.25 | 84.64 / 150.88 | 39.99 / 63.19 | 37.94 / 38.43 |
| deskdispatch | 4 | 14.37 / 287.87 | 13.82 / 20.61 | 14.10 / 14.88 | 14.02 / 15.00 |
| deskdispatch | 256 | 41.42 / 47.61 | 41.52 / 42.92 | 40.97 / 42.30 | 40.77 / 43.76 |
| desktoken | 4 | 11.73 / 157.97 | 12.43 / 12.66 | 12.93 / 13.14 | 12.55 / 13.42 |
| desktoken | 256 | 39.23 / 42.60 | 38.31 / 40.15 | 37.46 / 40.49 | 39.86 / 40.89 |

Those historical observer runs counted 7/259 visited directories per reference pass and the
same 7/259 per admission-validation pass (root, `.git`, manifest directory and
ordinary directories), one parsed manifest, one validation read, and zero reuse
per invocation. The unchanged in-process fixture separately proves the second
call performs zero additional reference parses/enumerations and one complete
validation traversal/read; it is **not** scan-free. Fresh-home outliers and the
large board variance show why these small samples cannot establish causal
telemetry overhead or a general latency target. This is an implementation
measurement, not independently recorded verification Evidence.

Pickup census at the implementation base: 41 command `main.go` files call
`CheckVerbActivation`: `issueboard`, `writeguard`, `deskclaim`, `fanoutloop`,
`deskpost`, `deskreconcile`, `deskmonitor`, `deskroster`, `desksupervise`,
`deskreply`, `deskgit`, `deskboard`, `deskdispatch`, `deskpathguard`,
`untrustcorpus`, `deskrun`, `deskrelease`, `deskadvisory`, `scanloop`,
`deskdisposition`, `deskdigest`, `reviewloop`, `deskflip`, `deskevidence`,
`deskinbox`, `deskrestamp`, `desktoken`, `verifyloop`, `deskboot`, `deskautolane`,
`deskread`, `deskfile`, `deskmerge`, `deskmigrate`, `deskversion`, `deskpr`,
`deskcomms`, `desklabel`, `deskwt`, `deskclose` and `deskcalibrate`. They inherit
the single owner; their custody/stop/command adapters are unchanged. Only the
three specified commands receive the compiled workload qualification here.

Security follow-up for the snapshot representation: the byte-parity regression
exercises different invalid-UTF-8 required/provided keys through the production
owner and separately plants raw filesystem names/diagnostics. The same-length dirty
edit pins content hashing independently of path/length. Additional owner mutations
pin root spelling, same-content filesystem identity replacement and validation
immediately before the first reused return, with edits during capture and before
reuse. Read-failure candidate exclusion and unreadable-then-deleted diagnostic
parity also have a production-owner mutation. The validation error predicate is
independently necessary: a trailing empty manifest-free directory can become
unreadable after capture, making fresh discovery fail while leaving the content
digest unchanged. A real permission-change regression first requires both the walk
error and identical digest, then checks that the owner returns the fresh error
instead of reusing. Removing only `err == nil` is killed by that regression.
The production predicate is unchanged. A host running as root, or a filesystem that
ignores the mode change, reports could-not-check/SKIP rather than a permission-test
pass; the mutation runner reports that case as unqualified, never killed.

The compiled-workload test resolves the existing Go module/build caches before
TestMain redirects HOME to its isolated roster fixture. Only the build child
receives those absolute cache locations; its proxy is off, its go-env file is
disabled, and runtime command children retain their private HOME and minimal
environment. An offline CI-like reproduction supplies caches only through the
original HOME's go-env file with GOMODCACHE/GOPATH/GOENV/GOFLAGS unset; the old
child build fails there and the corrected workload passes there. Full ordinary
package coverage also passes with explicit existing caches. The mutation runner first requires an unmodified passing
baseline for every selected discriminator and rejects nested build/tool failures
as unqualified (exit 6) rather than behavioral kills. A real undefined-symbol
child build after a passing baseline was rejected, as was an unmodified baseline
with an intentionally empty offline module cache; neither was counted as killed.

The raw-filename subcase could not run on the measured darwin filesystem, which
rejects invalid UTF-8 path bytes; it reports SKIP rather than pass. A separate
YAML binary component-id/optional-key fixture proves lossless handling at a second
parsed site on this platform. Linux raw-path execution is unobserved here; no Linux pass or CI execution is claimed.

The cold-path correctness follow-up removes the historical second traversal while
retaining complete independent validation before each reused return. Its workload
test compares the unchanged reference owner with a cold candidate capture on the
same physical 4/256-directory fixtures, one manifest, nine interleaved samples.
These are in-process owner timings with the same test observer, not compiled Git-base
binaries. OS caches are uncontrolled; the reference runs first in each pair. Both
paths must count one reference enumeration/read/parse, 7/259 reference directories,
zero validation reads/directories and zero reuse on every cold sample. Compiled
startup work is tested separately with the three actual command packages.

Candidate-lifecycle observations on 20 October 2026, Go 1.27.2 darwin/arm64,
non-race owner test, nine interleaved samples (milliseconds, p50/p95):

| Identical fixture | Reference owner | Cold candidate capture |
|---|---:|---:|
| 4 ordinary dirs, one manifest | 0.600 / 1.820 | 0.643 / 0.994 |
| 256 ordinary dirs, one manifest | 13.750 / 15.219 | 12.865 / 15.301 |

Each side counted one reference traversal/read/parse and zero validation work;
7/259 directories were visited. Timing variance and the fixed pairing order prevent
a causal speedup conclusion. The candidate still adds hashing, serialization and
lossless comparison cost; the structural improvement is removing the second cold
traversal, not eliminating all capture overhead or establishing a deployed win.

The actual compiled candidate-lifecycle workload separately observed these external
startup/refusal times, six samples per cell, with the same telemetry/home-state
limits as above (milliseconds, p50/p95):

| Command | Ordinary dirs | Fresh home, telemetry off | Reused home, off | Fresh home, on | Reused home, on |
|---|---:|---:|---:|---:|---:|
| deskboard | 4 | 12.30 / 244.06 | 11.99 / 12.44 | 11.82 / 12.76 | 12.21 / 12.60 |
| deskboard | 256 | 26.05 / 31.69 | 24.13 / 28.40 | 24.72 / 24.92 | 24.60 / 25.17 |
| deskdispatch | 4 | 14.95 / 268.21 | 14.68 / 15.07 | 15.28 / 16.21 | 12.66 / 13.21 |
| deskdispatch | 256 | 25.36 / 27.55 | 24.94 / 26.27 | 25.82 / 27.21 | 30.35 / 31.45 |
| desktoken | 4 | 11.42 / 171.96 | 10.96 / 11.44 | 10.72 / 11.08 | 10.62 / 11.07 |
| desktoken | 256 | 22.57 / 33.64 | 25.15 / 28.87 | 22.45 / 22.92 | 22.33 / 23.05 |

All three observer builds counted reference=1, parse=1, validation directories=0,
validation reads=0, reuse=0 on cold startup. The production candidate is available
only within that process. No current shipped entrypoint repeats activation, and
no cross-process reuse or speedup is claimed. The mandatory fresh validation before
any future reused return remains exercised by the in-package owner tests.

### Local file publication

Use `deskboard scratch` to create a private directory for a sweep. Choose unused
filenames in it for `--out` and `--feedback-out`. See the [migration example](../../docs/deskboard.md).
Keep `cell.env` as a regular file in its cell directory. For daily reports, use
real directories from the repository root through the date directory.

Unix credential caches use private directories (0700) and files (0600).
On Windows, a new cache directory gets a protected access list granting full
control only to the current user, including child files and directories. If the
directory already exists, give it those permissions before running the tool.
The tool refuses an incompatible access list and leaves it unchanged.

### Frozen review queue and local selection

`deskboard review-queue --out FILE` saves the complete review-observation-v1
artifact and prints a compact generation/cutoff summary. `reviewloop plan
--snapshot FILE --selection JSON --now RFC3339` joins it with explicit approved
priorities/capacity using shared `PlanCandidates`, with zero network calls. See
[the operator contract](../../docs/deskboard.md) for inputs, failure behavior,
compatibility and the separately gated live-adoption boundary.

### Qualified review caller handoff

The source-qualified review caller adapters reuse the existing `review-queue`,
`reviewloop plan --snapshot ... --selection ... --now ...`, and
`deskdispatch --kit review --observation FILE` interfaces. The optional
`deskboard throughput --review-observation FILE` reports review depth from that same
complete artifact with current scope/policy and a five-minute cutoff; an invalid
artifact blinds review depth without provider recollection. Other stages retain their
independent readers. See [caller compatibility](../../docs/review-efficiency-compatibility.md)
for supported producer/plugin versions, explicit monitor selection, legacy rollback,
coverage and qualification limits. This reader option does not activate an executor.
