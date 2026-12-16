---
brief: assay:assay:comms-core:02
title: Extract the comms server over the existing file backend
why: "A second service host cannot reuse package-main gateway logic. Extract the server and its existing file backend once so standalone and later composed hosts enforce the same rules."
wave: 1
depends: ["comms-core/01"]
unblocks: ["comms-core/03", "comms-core/04", "desktools-v2/42"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "The extraction moves admission, mailbox custody and drain behavior behind one authoritative path. A human confirms that no persisted-state, identity or activation change is hidden in the move."
design: DR-comms-server-extract
decision-issue: 6567
ruling: "https://github.com/medici-finance/assay/issues/6567#issuecomment-7750371945"
issues: []
schema: brief-v2
outcome: none
authored: 2026-10-13 by statusgen newbrief
sources:
  - "docs/proposals/non-ci-architecture/24-communications.md"
  - "freshness-checked 2026-10-13 at a435badbd1d245402407acd2a82a6abe5f37f637 after origin/main fetch"
version: 2
id: ca4dd298-1734-40bd-88cd-63ba5c34f5cf
decision-trigger: spec
exec-tier: strong
exec-tier-why: "Cross-package authority and compatibility must agree through real consumer flows."
domain: complicated
consumers:
  - "tools/desk/cmd/commsgw: fixed-here"
  - "tools/desk/cmd/commsloop: fixed-here"
  - "tools/desk/cmd/deskcomms: follow-up comms-core/03"
  - "comms/config: follow-up comms-core/04"
  - "deskd service host: out-of-scope (later integration after host and custody qualification)"
---

# Brief 02 — Extract the comms server over the existing file backend

## Context

files:
- `comms/server (new)`
- `comms/backend/file (new)`
- `tools/desk/internal/commsqueue`
- `tools/desk/internal/commstransport`
- `tools/desk/internal/commspolicy` (only if comms-core/01 splits the Assay adapter out of `internal/comms`)
- `tools/desk/cmd/commsgw`
- `tools/desk/cmd/commsloop`
- `comms/server/testdata (new legacy-state and host fixtures)`
- `docs/contracts.md`
- `docs/cellctl-comms.md`
- `changelog/comms-server.md` (planned)

facts:
- At a435badbd, commsgw owns admission/listeners and commsloop owns drain/routing; commsqueue defines shared file state and also holds a forge-reaching quarantine filer (`tools/desk/internal/commsqueue/quarantine.go`: `DeskfileIssueFiler`, and after #2731 `internal/deskkit`'s `FileDeskIssue`), which is a second coupling beside laneacl→deskkit. Native dispatch and role-bound effects are coupled to the command composition. Refactoring must not enable them.
- Source snapshot: 2026-10-13, a435badbd1d245402407acd2a82a6abe5f37f637. Refresh code, claims and PRs before dispatch; no implementation is claimed here.

layering: comms/server for message use cases, file backend for transition state; existing runtime owner retains native dispatch.
single-point-of-failure: service admission remains authoritative; client preflight is advisory, and existing transport/custody and effect-boundary controls remain independent checks.
design-fit:
  owner: comms/server for message use cases, file backend for transition state; existing runtime owner retains native dispatch
  contract: docs/proposals/non-ci-architecture/24-communications.md
  retires: command-local duplicated or unimportable implementation only after callers move
  weight: no additional daemon or broker; narrow public packages and compatibility fixtures
  why-add: reuse the existing implementation across clients/hosts without exporting authority

The L scope is intentional: producer and drain must move against one file-state contract
in the same change to avoid incompatible queue writers/readers. No broker integration is included.

## Read first

- [Communications target](../../proposals/non-ci-architecture/24-communications.md).
- [Library boundary](../../library-first.md) and [host comms](../../cellctl-comms.md).
- Existing tests beside the source paths above.

## Human decision

At pickup, produce a compatibility and authority report before approval. It must identify
every changed credential source, accepted message, refusal, persisted record and public API.
The intended scope preserves the existing trust and activation profile.

Options:
1. **Approve the bounded extraction (recommended)** — accept the reviewed report with the existing authority and disclosure controls preserved.
2. **Narrow or revise** — remove incompatible changes and resubmit the report.

Default if no answer: none — blocks until answered.

Ruled 2026-12-15: option 1, with C1(a), C2(a) and C3, on decision issue #6567 (the `ruling:`
frontmatter link), over the report in
[issuecomment-7721920321](https://github.com/medici-finance/assay/issues/6567#issuecomment-7721920321).
The ruling authorizes the implementation draft PR only. The design record is
[DR-comms-server-extract](../decisions/DR-comms-server-extract.md).

## Ground rules

Feature branch and draft PR only; no live infrastructure, activation, release or merge.
Do not alter completed Evidence or claim verification as the implementer. Keep supported-path
fixes independently shippable and preserve their tests when moving code. Proposed paths and
test names below are deliverables, not claims they already exist.

## Task

1. Extract Send/Poll/Ack use cases and explicit authentication, authorization, filtering and backend ports. Require policy at construction; never default missing policy to allow. Trusted transport supplies caller identity.
2. Move the generic file-queue code (accepted/held records, mailbox, acknowledgments) behind comms/backend/file without changing persisted state or advertising broker-grade durability. `tools/desk/internal/commsqueue/quarantine.go` is not generic: `DeskfileIssueFiler` shells out to `deskfile`, and `FileDeskIssue` imports `internal/deskkit`. Keep both in `tools/desk` behind a quarantine-filing port that the server calls and the Assay composition satisfies; the public backend must not import them. Move messaging filter/drain orchestration into reusable service code; invoke the existing Assay policy adapter. Keep native dispatch and forge effects outside the public library.
3. Make commsgw a composition/listener host and commsloop a supervised adapter; preserve local socket/pipe custody, A2A mTLS admission, dedupe, rate limits, stop checks, held records and mailbox ownership. Both listeners must call the same authoritative service path.
4. Run old persisted-state fixtures through the extracted backend. An independently constructed host fixture must send, filter, poll and acknowledge. Bypass the CLI and mounted listener in negative cases; missing authorizer, forged identity, unauthorized mailbox and filter failure must refuse or hold.
5. Preserve all native-dispatch safety tests at the Assay boundary. No broker, network forwarding, new identity grants, full-mode enablement or real deskd integration belongs in this extraction. Document public host construction and remaining deployment limits.

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check +flow +dereference | `cd comms && GOWORK=off go test -count=1 -v ./... -run '^TestServerCompatibilityFlow$' > ${TMPDIR:-/tmp}/comms-core-02-flow.log 2>&1 && grep -F -- '--- PASS: TestServerCompatibilityFlow ' ${TMPDIR:-/tmp}/comms-core-02-flow.log` | exit 0; `TestServerCompatibilityFlow` replays legacy accepted/held/acked file-state fixtures through `comms/server` over `comms/backend/file`, then an independently constructed host fixture sends, filters, polls and acknowledges with results equal to the legacy ones |
| 2 | check +flow | `cd comms && GOWORK=off go test -count=1 -v ./... -run '^TestServerBypassRefused$' > ${TMPDIR:-/tmp}/comms-core-02-boundary.log 2>&1 && grep -F -- '--- PASS: TestServerBypassRefused ' ${TMPDIR:-/tmp}/comms-core-02-boundary.log` | exit 0; `TestServerBypassRefused` calls the service directly (no CLI, no listener): a missing authorizer, forged identity, unauthorized mailbox and a failing filter each refuse or hold |
| 3 | check | `(cd comms && GOWORK=off go test -count=1 ./... ./server ./backend/file && cd ../tools/desk && GOWORK=off go test -count=1 ./cmd/commsgw/... ./cmd/commsloop/... ./internal/commsqueue/... ./internal/commstransport/...)` | exit 0; existing and moved tests pass |
| 4 | check | `(cd comms && GOWORK=off GOOS=windows go vet ./... ./server ./backend/file && cd ../tools/desk && GOWORK=off GOOS=windows go vet ./cmd/deskcomms ./cmd/commsgw ./cmd/commsloop)` | exit 0; Windows compile/vet only, not a native-runtime witness |
| 5 | check +flow | `cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/commsgw -run '^TestGatewayListenersShareServicePath$' > ${TMPDIR:-/tmp}/comms-core-02-mounted.log 2>&1 && grep -F -- '--- PASS: TestGatewayListenersShareServicePath ' ${TMPDIR:-/tmp}/comms-core-02-mounted.log` | exit 0; the test runs in the module that owns the gateway host: the local socket/pipe and A2A listeners both reach the same service path, and the quarantine-filing port is satisfied by the Assay adapter, not by the public module |
| 6 | check +mutation | `m=$(mktemp -d)/muhar && cd tools/desk && GOWORK=off go build -o "$m" ./cmd/muhar && GOWORK=off "$m" -j 1 -spec cmd/commsgw/comms-server-mutations.json` | exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; `Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate.`: dropping the mailbox cell binding, accepting a missing authorizer, delivering on a failing filter, changing record indentation, building the A2A listener off the shared service, dropping the Assay quarantine filer, dropping the local prose filter, checking peer authentication before building the service, reading the queue past an armed stop, retiring a message whose quarantine failed, redelivering an acknowledged notice and dropping commsloop's quarantine filer each turn a named test red (added with the comms-core/02 implementation) |

## Pre-mortem

A moved parser silently widens acceptance: flow fixtures include structurally valid but
policy-forbidden messages. A client gains server authority: boundary tests walk transitive
imports and exercise bypass/refusal paths. A named test disappears: Verify requires its
PASS line, not only go test exit 0. An old persisted message or CLI stops working: the
legacy fixture and command suites remain required. Review checks semantic-owner duplication
and whether the declared dependency closure is narrow enough; those are not claimed by a
line-count assertion.

## Evidence

<!-- Independent verifier records commands, exits, output, revision, date and identity. -->
Verification-Table: delivery=b4dde2c24704a110f3a849af00ee8dd329e24dc5 base=7c931a651060349f33baab342723744c531a4018 original=7c931a651060349f33baab342723744c531a4018

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd comms && GOWORK=off go test -count=1 -v ./... -run '^TestServerCompatibilityFlow$' > ${TMPDIR:-/tmp}/comms-core-02-flow.log 2>&1 && grep -F -- '--- PASS: TestServerCompatibilityFlow ' ${TMPDIR:-/tmp}/comms-core-02-flow.log` | pass exit=0 | sha256:d41d7f5eceb7 | 2026-12-16 | assay-verifier-app[bot] @ 34785624361f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=534b354129dc red rc=1 · head=34785624361f · delivering=b4dde2c24704 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
| 2 | `cd comms && GOWORK=off go test -count=1 -v ./... -run '^TestServerBypassRefused$' > ${TMPDIR:-/tmp}/comms-core-02-boundary.log 2>&1 && grep -F -- '--- PASS: TestServerBypassRefused ' ${TMPDIR:-/tmp}/comms-core-02-boundary.log` | pass exit=0 | sha256:d2c3a9edccef | 2026-12-16 | assay-verifier-app[bot] @ 34785624361f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=534b354129dc red rc=1 · head=34785624361f · delivering=b4dde2c24704 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000002.log |
| 3 | `(cd comms && GOWORK=off go test -count=1 ./... && cd ../tools/desk && GOWORK=off go test -count=1 ./cmd/commsgw/... ./cmd/commsloop/... ./internal/commsqueue/... ./internal/commstransport/...)` | pass exit=0 | sha256:50d70951e93b | 2026-12-16 | assay-verifier-app[bot] @ 34785624361f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=534b354129dc green rc=0 · head=34785624361f · delivering=b4dde2c24704 output=sha256:74e0795b76757842352d7392208f5ef9c74d3dd44777f6fdc45faafab5f384e9 log=row-000003.log |
| 4 | `(cd comms && GOWORK=off GOOS=windows go vet ./... && cd ../tools/desk && GOWORK=off GOOS=windows go vet ./cmd/deskcomms ./cmd/commsgw ./cmd/commsloop)` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-16 | assay-verifier-app[bot] @ 34785624361f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=534b354129dc green rc=0 · head=34785624361f · delivering=b4dde2c24704 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000004.log |
| 5 | `cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/commsgw -run '^TestGatewayListenersShareServicePath$' > ${TMPDIR:-/tmp}/comms-core-02-mounted.log 2>&1 && grep -F -- '--- PASS: TestGatewayListenersShareServicePath ' ${TMPDIR:-/tmp}/comms-core-02-mounted.log` | pass exit=0 | sha256:c38ee36b4ad6 | 2026-12-16 | assay-verifier-app[bot] @ 34785624361f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=534b354129dc red rc=1 · head=34785624361f · delivering=b4dde2c24704 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000005.log |
| 6 | `m=$(mktemp -d)/muhar && cd tools/desk && GOWORK=off go build -o "$m" ./cmd/muhar && GOWORK=off "$m" -j 1 -spec cmd/commsgw/comms-server-mutations.json` | author-added; execution exit=0; no acceptance credit | sha256:c9da94f22cce | 2026-12-16 | assay-verifier-app[bot] @ 34785624361f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=534b354129dc red rc=1 · head=34785624361f · delivering=b4dde2c24704 output=sha256:d29676a7faee39c5bf89f1fe3a95f83a25597dffc8bb4936d8c4ea41b38f2230 log=row-000006.log |
Verification-Attestation: medici-finance/assay#9105 run=d8819144d15414b6f0f6d0916bc802a6b0f03cbcc36d3167ae7247f534df5f89 source=34785624361f9adda6fd6f29eeaac17a52e2a514 brief=docs/streams/comms-core/brief-02-extract-the-comms-server-over-the-existing-file-backend.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Verifier: non-implementer, model claude-opus-5-5, tier strong. Host statusgen v1.0.103, darwin arm64, KUBECONFIG=/dev/null, verifier Git environment (global and system config off, no terminal prompt), inherited Go caches. Source 34785624361f9adda6fd6f29eeaac17a52e2a514 on main, attestation medici-finance/assay#9105. `deskdispatch --check-verifier` exited 0 before each attempt and after these Evidence edits. Delivery: merge b4dde2c24704 (medici-finance/assay#8975), first parent 534b354129dc. All six rows are class `check`, not `check:ci`, so they ran in the host lane without the network-off sandbox. No container lane or admission bracket was used.

The Verify table is protected. The delivery changed it, adding row 6 (the muhar mutation row). The `Verification-Table` record above therefore names the merge-base of the delivery's two parents (7c931a651060) as base and original. At that commit the table holds rows 1-5. verifyrun witnessed row 6 as author-added, so it earns no acceptance credit.

Row accounting, one line per original row:
- Row 1: pass exit=0. Red rc=1 at base 534b354129dc: `TestServerCompatibilityFlow` does not exist at base (git grep finds no definition), so the PASS grep fails. Discriminating.
- Row 2: pass exit=0. Red rc=1 at base: `TestServerBypassRefused` does not exist at base. Discriminating.
- Row 3: pass exit=0. Green rc=0 at base: the same `go test` set passes on 534b354129dc (comms/contract, commsgw, commsloop, commsqueue and commstransport all ok). Non-discriminating.
- Row 4: pass exit=0 with empty output. Green rc=0 at base: Windows `go vet` of comms and the three commands passes before the change too. Non-discriminating.
- Row 5: pass exit=0. Red rc=1 at base: `TestGatewayListenersShareServicePath` does not exist at base. Discriminating.
- Row 6 (author-added, no acceptance credit): execution exit=0 at head. At base it is red because the mutation spec file does not exist there. A separate supplemental re-run at head printed "Harness healthy: baseline GREEN, positive control CAUGHT." and "Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate."

The brief carries sensitive-data: yes, so every row is risk-bearing and owes a discriminating fail-first witness. Rows 3 and 4 are regression and compile guards. They pass with or without the change, so they cannot discriminate. No row failed at head.

Supplemental consumers witness. This is not a Verify row and earns no acceptance credit:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| S1 | `statusgen --root . --consumers --brief comms-core/02 --delivery b4dde2c24704a110f3a849af00ee8dd329e24dc5 --base 534b354129dcfc964bbde1248c6e0a51825cb77c` | exit=0; summary: 4 corroborated, 0 disproved, 1 unchecked | sha256:94038f2acb6f | 2026-12-16 | assay-verifier-app[bot] @ 34785624361f (on-behalf-of human:ian) (forge-identity) |

- Corroborated: tools/desk/cmd/commsgw fixed-here, tools/desk/cmd/commsloop fixed-here, tools/desk/cmd/deskcomms follow-up comms-core/03, comms/config follow-up comms-core/04.
- Unchecked: deskd service host, out-of-scope. That is a judgement for the reviewer.
- PRODUCER-DELIVERY: COULD-NOT-CHECK, the instrument's standard limit.
- `statusgen --lint` gives a NOTICE that this brief declares consumers but no Verify row runs `--consumers`.

Attempts:
- Attempt 1, 2026-12-16T17:21:20Z to 2026-12-16T17:22:36Z, 6 rows, plain host run without `--fail-first`: discarded (superseded). It recorded no fail-first witness, which a risk-bearing closure needs. Its witness was not kept.
- Attempt 2, 2026-12-16T17:30:15Z to 2026-12-16T17:31:11Z, 6 rows, `--acceptance-record --fail-first --delivering-commit b4dde2c24704 --base 534b354129dc`, verifyrun exit=1 (non-discriminating rows 3 and 4). This is the table above.

Risk-bearing values (sensitive-data: yes). The enumeration covered the non-test Go diff 534b354129dc..b4dde2c24704, re-read at head, ranked by irreversibility. Persisted-state literals rank first, because a change would strand legacy queue state on disk. Each one was checked byte-identical against the pre-extraction code, which the brief requires ("without changing persisted state"). The legacy fixtures under comms/server/testdata/legacy exercise them.
- RISK-VALUE: DERIVED — directory mode `0o700` @ comms/backend/file/file.go:101 (also :181, :245) and file mode `0o600` @ comms/backend/file/file.go:110 (also :185, :248) — the queue holds message bodies, so access is owner-only. The values are byte-identical to tools/desk/internal/commsqueue/queue.go:77, :86, :165, :169, :225, :228 at base 534b354129dc, which keeps existing queues readable and no wider than before.
- RISK-VALUE: DERIVED — `JournalName = "journal.log"` @ comms/backend/file/file.go:63 — equal to the inline literal at tools/desk/internal/commsqueue/quarantine.go:153 at base. That is the name commsloop reads (tools/desk/cmd/commsloop/sweep.go), and comms/server/testdata/legacy/journal.log replays it.
- RISK-VALUE: DERIVED — queue layout `"accepted"` @ comms/backend/file/file.go:66, `"held"` @ :69, `"mailbox"` @ :73, `"acked"` @ :78 — the string-literal sets of the old queue.go and the new file.go differ only in error prefixes and the import path. The legacy fixture tree (accepted/, held/, mailbox/cell-a/the-desk/acked/) is read back unchanged by `TestServerCompatibilityFlow` (row 1).
- RISK-VALUE: DERIVED — `JournalKindRefused = "refused"` @ comms/backend/file/refusal.go:28 and `RefusalPeerUnauthenticated = "peer-unauthenticated"` @ comms/backend/file/refusal.go:38 — the literal set of the moved refusal.go is identical to the pre-extraction file at base. Only the import changed.
- Reversible operational knobs rank last and need no derivation. The rate check `len(kept) >= r.Limit` @ comms/server/server.go:415 is identical to tools/desk/cmd/commsgw/precheck.go:259 at base. `defaultRateLimit = 120` and `defaultRateWindow = time.Minute` @ tools/desk/cmd/commsgw/deps.go:30-31 are unchanged by the delivery.

Gate is human, with sensitive-data: yes. This run is evidence-only and flips no status.

**VERIFY: FAIL** — rows 3 and 4 are non-discriminating risk-bearing rows: green rc=0 at base 534b354129dc and pass at head 34785624361f (the medici-finance/assay#8409 class, needing a check-definition repair). Rows 1, 2 and 5 pass and are red at base. Row 6 is author-added with no acceptance credit. No row failed at head.

## Review

Gate: human. Confirm the compatibility report, actual served/direct bypass cases, and
that no new identity grant, full-mode activation or broker switch was hidden in extraction.
