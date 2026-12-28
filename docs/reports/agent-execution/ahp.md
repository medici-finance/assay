# Agent Host Protocol session access (agent-execution/12)

Decision: **retain the deskd terminal baseline and defer an AHP trial.**

AHP removes no existing deskd code, and it avoids no planned work, because no brief plans the one surface it would serve. The experiment does show one new operator capability: a viewer can name the pending tool call from structured state, which the terminal path cannot do from bytes. That capability keeps controls equal to today's only if deskd adds three things AHP 1.1.0 does not supply: a binding to the desk's incarnation, a read-only grant (authority to observe without authority to answer, held per operator behind deskd's one bridge connection), and an honest history label. AHP does supply connection-level read revocation: an empty token revokes, and later reads return `-32009`. All of it was shown on a synthetic fixture, never against a real host. A trial needs the evidence listed under [What a trial would need](#what-a-trial-would-need). Adoption needs a separately reviewed migration brief.

## Architecture pickup: continue

- **Sources.** The brief's freshness point is `796b690b4e`; this study ran on `origin/main` at `8252cd7605`. Between the two, none of the comparison subjects changed: `deskd/internal/terminal` was last touched at `ffb1e38e6b`, `deskd/internal/serve/v1_terminal.go` and `v1_terminal_actions.go` at `4494f17344`, and `spec/loop-admin-runner-v1.md` at `9f2ce5006b`. Proposals 11 and 21 were last touched at `858469a1b2`, proposals 12 and 27 at `d0f46083a7`, and cell-api/04 at `665ac6653c`. The only architecture change in that range is a new proposal, 30-population-rehearsal, which does not bear on session access.
- **Coverage.** All five listed sources, the Cell API board, the runner contract and the deskd baseline were read. AHP was read from the public specification site and the upstream repository's README and CHANGELOG. No SDK was installed or run.
- **Continue.** Nothing on the brief's path has moved. The experiment follows `loopadmin` conventions: standard library only, no new dependency, mutation entries in `loopadmin/testdata/mutations.json`. It uses no build tag, because the Verify rows run untagged and nothing in it touches a network or a process.
- **Hold:** none. An open architecture proposal for optional AHP observation edits proposals 11, 12 and 27 and adds its own changelog fragment. This study touches none of those files and takes no position on that proposal.

## AHP pins

| Item | Pin |
|---|---|
| Specification | 1.1.0, tag `spec/v1.1.0`, commit `a501ea480fde1adc2675243039cb6195085f4b96`, released 2026-11-13 (the CHANGELOG dates it 2026-11-12). The 1.0.0 release is `5f16d81bb7045b66d7bc768d244feab75002d943`; 1.2.0 is a draft. MIT licence. |
| Pages read | specification overview, lifecycle, the chat, session and terminal channel pages, reconnect, authentication and error codes, as served on 2026-12-19 |
| Caveat | The site does not version its pages. The lifecycle page's example still offers `"protocolVersions": ["0.3.0"]`, so a page may lag the tag. Behaviour below is cited from the page text, not the example. |

These are the protocol facts the comparison depends on:

- **Wire.** JSON-RPC 2.0, transport-agnostic; WebSocket is common.
- **Version negotiation.** `initialize` carries `protocolVersions[]`. A host that supports none of them returns `-32005 UnsupportedProtocolVersion` with `data.supportedVersions` and closes the connection.
- **No capability exchange.** An optional field that is absent means the feature is unsupported. The terminal channel (`RootState.terminals?`) and telemetry both work this way.
- **Session identity.** The client chooses the session URI, `ahp-session:/<uuid>`. `-32003 SessionAlreadyExists` applies only while that URI is in use. The pages state neither whether a URI may be reused after dispose nor whether it is stable across host restarts. Nothing in the protocol identifies an incarnation.
- **Recovery.** A subscribe snapshot is `{resource, state, fromSeq}`: state at a sequence number. `reconnect` returns either a replay of actions or, when the gap exceeds the replay buffer, a fresh snapshot. It sends no error and no gap marker, and the buffer size is not stated. When `view.turns` is absent, the host returns the turns it retains, which need not be the full history.
- **What is not replayed.** Telemetry, `auth/required` and protocol notifications are never replayed, and telemetry carries no `serverSeq`.
- **Tool calls.**
  - Statuses: streaming, pending-confirmation, running, auth-required, pending-result-confirmation, completed, cancelled.
  - `chat/toolCallConfirmed` on a call that is not pending MUST be rejected, and ordering is server-wins by `serverSeq`.
  - The chat channel page names no action that completes a tool call. `chat/turnComplete` force-cancels non-terminal calls.
- **Terminal channel.** It is optional. Its scrollback length is implementation-defined and either side may trim it. It has no byte offsets, and recovery is by a new snapshot. `terminal/input` is side-effect-only, and the page warns that write-ahead reconciliation is unsafe for it.
- **Authorization.**
  - The `authenticate` command follows RFC 9728 and RFC 6750, and an empty token revokes. `auth/required` gives the reason `required` or `expired`.
  - `-32009 PermissionDenied` exists, and the reconnect `missing` list covers resources the client is "no longer permitted to observe".
  - The pages state no per-client read-only permission.

## Task 1: trace and replacement inventory

### One terminal observation, source to consumer (present today)

1. **Process.** `terminal.NewRegistry` and `terminal.NewSupervisor` are wired in `deskd/cmd/deskd/main.go` (lines 276 and 671). The Supervisor attaches through `Registry.attachHandle` (`registry.go`, called at `supervisor.go:386`); `Registry.Attach` has no non-test caller. It attaches a target that `CapabilityFor` classifies: `host-pty` for local desks, `docker-exec` for containers, `unsupported` on Windows, and `could-not-check` for pods.
2. **Buffer.** Output enters the handle's ring (`ring.go`). The ring is memory only, holds 1 MiB and 10,000 lines by default, evicts whole lines, and is addressed by a cumulative byte cursor.
3. **Wake.** A `Follower` (`follow.go`) is a coalesced wake. It reads the ring by cursor, so live delivery and replay share one path, and it holds no session reference, so it cannot write.
4. **Route.** `handleV1TerminalStream` (`serve/v1_terminal.go`) serves `GET /v1/desks/{id}/terminal/stream`.
   - Gates, in order: 503 when not wired, then 403 from `deskAuthorized`/`cellAuthorized` (checked per cell, before the desk lookup), then 404, then 500.
   - Events: `terminal.output`, `terminal.state` and `resync` (`contract/events.go`).
   - The SSE event id is the byte cursor, and `Last-Event-ID` resumes from it. An unhonourable cursor gets one `resync` event and then the whole window.
5. **Client.** `contract.Client.TerminalStream` (`deskd/internal/contract/client.go:129`) opens the stream.
6. **Consumer.** Cockpit has only generated types (`deskd/cockpit/src/client/v1.d.ts`) and no terminal view in `src`. Cockpit's move onto the public API is cell-api/04, still `todo`.
7. **Deployment evidence.** Could-not-check. No cluster or deployed instance was contacted, and cell-api/05–07, the packaging, operator and handover briefs, are all `todo`.

### One hypothetical conversation (absent today)

An AHP host would publish chat and session actions. A read-only subscriber behind deskd would reduce them; it does not exist, and `loopadmin/experiments/ahp` models it offline. deskd would then need a new route or event family, and a Cockpit conversation view would render it. Neither exists, and no brief plans them. A grep of every brief for a conversation, chat or transcript view finds only this brief. cell-api/04 scopes Cockpit to reads, status and reconnect.

### Replacement rows, refreshed

| # | Baseline | Code present | Routes mounted | Tests | Remaining callers and planned clients | Owner | What AHP could replace or avoid | What remains | Removable / avoided |
|---|---|---|---|---|---|---|---|---|---|
| 1 | Stream, ring and follower: `serve/v1_terminal.go`, `terminal/ring.go`, `terminal/follow.go` | yes | `GET /v1/desks/{id}/terminal/stream` | `TestRingEvictCopiesOnce`, `TestRingReadFromBoundaries`, `TestFollowerWakesCoalesceBytesDoNot`, `TestFollowerLifecycle`, `TestTerminalStreamResumeIsByteExact`, `TestTerminalStreamUnhonourableCursorsResync`, `TestTerminalStreamRefusesUnauthorizedDesk`, `TestTerminalStreamSlowClientNeverBlocksTheDesk`, `TestTerminalStreamStalledClientIsReclaimed`, `TestTerminalStreamIsReadOnlyAndHonest` | `contract.Client.TerminalStream`; Cockpit types; cell-api/04 (planned) | deskd terminal; route under R7 (cell-api) | Snapshots and ordered actions could replay turns, so a second scrollback buffer for turns is avoidable. No brief plans one. | Byte offsets, raw replay and resync. AHP's terminal channel has no byte cursor and an implementation-defined scrollback, so byte parity cannot be proven and no ring can go. | 0 / 0 |
| 2 | Registry, attach and state: `terminal/registry.go`, `capability.go`, Supervisor | yes | `GET /v1/desks/{id}/terminal` | `TestTerminalHandleReadRefusesUnauthorizedCell` and the registry tests in `internal/terminal` | Supervisor (only attach caller); serve handlers | deskd terminal | Host root state could list a host's own sessions and activity. | Desk membership (`<cell>/<role>`), driver attachment, replacement epoch, capacity and liveness. An AHP host knows its own sessions, not cell desks. | 0 / 0 |
| 3 | Writes and custom sessions: `serve/v1_terminal_actions.go`, `terminal/send.go`, `terminal/sessions.go` | yes | `POST /v1/desks/{id}/terminal/send`, `POST` and `DELETE /v1/sessions` | `internal/serve` and `internal/terminal` send and session tests (Verify 5) | contract client `Send`; cell-api/04 (planned) | R7 operator access | Typed turns and session create/dispose could stand in for text entry and custom-session plumbing on AHP-native hosts. | Arbitrary keystrokes, atomic wait-then-send under the send lock, epoch binding re-checked after the wait, authority re-checked after the wait, three-state outcome, audit and process lifetime. AHP session URIs are client-chosen and carry no incarnation. | 0 / 0 |
| 4 | Hypothetical Cockpit conversation view | no | no | none | none planned; cell-api/04 scopes Cockpit to reads, status and reconnect | none | Turns, tool events and pending prompts instead of terminal parsing. The experiment shows the pending call id is recoverable from state and never from terminal bytes. | Shell, selection, rendering, terminal fallback and operator content outside the session. | Possible new operator capability; not avoided work |
| 5 | Cell API /01–04: contract, service, authorization, thin clients | the route table and client exist in `deskd/internal/contract`; briefs 01–04 are `todo` | the terminal routes above, plus the cell reads | `internal/serve` | CLI, MCP and Cockpit via cell-api/04 | R7 (cell-api) | Negotiation and reducers could serve host state. A separate session event format cannot be omitted while terminal-only hosts remain. | Generated client, cell-wide SSE and resync, CLI/MCP parity, filtering and mounted authorization. AHP adds a second event format, translation and a second replay. | 0 / 0 |
| 6 | agent-execution /04–05 and /10–11 | /10 has an experiment; the rest are `todo` | none | `loopadmin/experiments/pirunner` (tagged) | /05 projection (planned) | agent-execution | Tool-call status and `inputNeeded` as observations for /05's projection. | Runner recovery, writer fencing, effects, handoff, evidence and acceptance. AHP has no generation fence, and the runner contract's "unknown stays unknown" has no AHP counterpart. | 0 / 0 |

Nothing is removable: no row's replacement meets the original obligations, so no last caller has anywhere to migrate under cell-api/07. Nothing is avoided either: the only row with a saving, row 4, names no owning brief.

## Task 2: comparison method and client classification

**Fixtures, not interoperability.** `loopadmin/experiments/ahp/testdata/session.json` is a hand-written fixture. Its chat and session type strings are names the 1.1.0 channel pages document. Two labels are synthetic and marked as such in the file: `session/ready` and `terminal/data`. The fixture invents no tool-completion action; call-6 is left `running`. `expected.json` was written by reading the fixture, not by running the code. No AHP implementation, SDK or host was executed. The upstream repository publishes JSON Schemas and inline examples, but no conformance suite or recorded transcripts were found to pin against.

**Terminal arm.** `terminal.go` models the deskd ring's cursor and reset semantics so both arms run on the same output. The real ring and stream are exercised unchanged by Verify 5, because `loopadmin` may not import `deskd`.

| Product | Role | Support | Basis |
|---|---|---|---|
| VS Code | host and client | native | It is the reference host, and it ships a client. |
| GitHub Copilot | unknown | unknown | The specification uses a `copilot` provider id in examples only. No product support is stated. |
| Claude Code | agent behind a host | bridged | Via AgentConnect over ACP, and a third-party `ahpd` plugin. Not native. |
| Codex | agent behind a host | bridged | Via AgentConnect/ACP. |
| Pi | agent behind a host | bridged | Via the third-party `pi-ahp` and `ahpd`. |

SDKs exist for Rust, TypeScript, Kotlin, Swift, Go and .NET; the Go module is `github.com/microsoft/agent-host-protocol/clients/go`. An SDK speaks the wire protocol. It does not make an agent AHP-native, and optional channels such as `terminals` are per host, not per SDK.

## Task 3: scenarios and results

The results below come from `GOPROXY=off go -C loopadmin test -count=1 -v ./experiments/ahp`, run on 2026-12-19 at `8252cd7605` plus this change.

| Scenario | AHP subscriber | Terminal baseline (AHP off) |
|---|---|---|
| Viewer A attached before seq 1, live to 12 | pending `[call-7]`, `inputNeeded [call-7]`, complete history | screen bytes only; no call id |
| Viewer B attached at seq 5 | the same state and pending call; gap `{1–5}`, complete=false | n/a |
| Duplicate delivery of seq 9 | ignored (`dups=1`), state unchanged | n/a (the cursor makes replays idempotent) |
| A disconnects at 7; buffer 8; host reaches 12 | replay, 522 JSON bytes, complete=true | disconnected at seq 7, so cursor 31 with a 32 B ring: no resync, 8 raw bytes |
| B disconnects at 3; buffer 3; host reaches 12 | host sends a snapshot with no gap marker; the viewer records gap `{4–12}`, complete=false; 338 JSON bytes | disconnected at seq 3, so cursor 16, which is exactly the window start: no resync, 23 raw bytes, nothing lost |
| Independent terminal case: disconnected at seq 2, before any output (no AHP pair) | n/a | cursor 0, older than the window: one `resync`, 23 bytes (the whole window); the first 16 bytes are lost and the loss is signalled |
| A and B after recovery | identical state, the one pending call `call-7` | n/a |
| Telemetry dropped: two viewers with complete action history; the second batch is dropped on the way to one of them | the drop leaves no trace: the action observation and state are identical to the viewer that got both batches, no gap appears, and neither viewer claims complete telemetry (received 2 and 1) | n/a |
| Desk replaced under the same URI, `call-7` pending again | the viewer sees the new incarnation, discards old state and re-snapshots (seq 4, complete=false). The bound gate refuses the stale answer: **0 writes**. The naive URI+call gate is fooled: 1 write (negative control). | the deskd send path binds to the handle epoch (`send.go`) |
| Authority revoked between view and answer | the gate refuses: **0 writes** | deskd re-checks authority after the wait (`ErrRevoked`) |
| Read access revoked | AHP's own connection-level refusal: poll, reconnect and subscribe each return `-32009`; the disclosure count does not grow; rendered state is dropped. Revoking one operator behind deskd's shared bridge connection is deskd's job, because AHP sees only the connection. | per-cell 403 before the desk lookup |
| Unsupported version (host 2.0.0, client 1.1.0) | `-32005`; no conversation | the deskd terminal stays available |
| Host with no terminal channel | conversation shown; no terminal bytes leak in from chat | the deskd terminal stays available |
| Desk with no PTY backend (`unsupported`) | conversation shown; terminal **absent**, never synthesized | absent |
| Pod (`could-not-check`), AHP off | none | absent, with the reason |
| Write outcome unknown over AHP | reported; exactly one write, **never retried** on AHP or terminal | `ErrOutcomeUnknown` is never retried |

The byte figures are for this fixture only: JSON envelope bytes for AHP and raw bytes for the terminal. They show the shape of the difference, not a rate. Each terminal cursor is derived from the disconnect point of the AHP viewer beside it (`CursorAt`). AHP's replay carries every structured action, terminal content included. The terminal arm carries only bytes. At B's disconnect point, the terminal arm loses nothing while AHP falls back to a snapshot and loses the history of seq 4–12. The two buffer sizes, 3 actions and 32 bytes, are independent test choices, so this shows that the outcomes differ, not that one buffer is larger. When the terminal arm does lose a range, as in the independent seq-2 case, it says so with `resync`. AHP signals nothing, so the viewer has to infer the gap itself. The correction strengthens the baseline and leaves the decision unchanged.

**Negative controls.** Seventeen mutation entries are in `loopadmin/testdata/mutations.json`, and all seventeen are killed: `GOWORK=off go run ./mutate -map testdata/mutations.json -test <Name>` for `TestViewerRecovery`, `TestSessionBinding` and `TestFallback`. Each mutation removes one guard:

- the snapshot gap, and duplicate suppression;
- the terminal cursor taken from the disconnect point;
- the telemetry-never-complete rule, and recording delivered telemetry;
- the incarnation check, read revocation, and the viewer's incarnation reset;
- a confirmation that neither publishes unpublished actions nor leaves a `serverSeq` gap, and that keeps each telemetry batch after the action it followed;
- the judge's complete-history and stale-identity checks;
- the real-PTY requirement;
- terminal survival when the version is unsupported;
- version negotiation that answers only with a version the client offered and the host supports, so a shared major alone gets `-32005`;
- the no-retry rule.

`TestSessionBinding` also keeps the naive gate as a standing negative control.

## Task 4: options

| | Terminal only (baseline) | Optional read-only subscriber behind deskd | Assay as an AHP host for external clients (paper only) |
|---|---|---|---|
| Dependencies | none new | an AHP client: the Go SDK, or a hand-written JSON-RPC client over WebSocket. Either needs a dependency risk review | an AHP server surface, authentication per RFC 9728/6750, and the protocol's state model mapped onto desks |
| Maintenance | current | two adapters per desk (terminal and AHP), a version-negotiation matrix, a translation into deskd events, an incarnation map that AHP does not carry, and tracking a 1.x specification with a 1.2.0 draft | everything in the subscriber column, plus serving every external client's assumptions. AHP's client-chosen session URIs and per-client permissions it does not state would sit on R7's boundary. |
| Affected briefs | none | cell-api/02–04 (a new event family and client), agent-execution/05 (observations), and the R7 authorization rows | cell-api/01–04 and /07, the R7 proposal (a new ingress, which proposal 21 withdrew as a separate ingress), and agent-execution/03–05 |
| Tests | Verify 5, unchanged | this experiment's three tests become acceptance tests against a real host, plus executed interop | conformance against external clients, plus every R7 refusal test re-run over AHP |
| Rollback | n/a | switch it off. The terminal path is decided first and independently (`Select`), so nothing depends on AHP. | hard, because external clients would come to depend on it |
| Smallest next change | none | a brief that captures one executed transcript from a local reference host or the Go SDK, offline, and replays it through `TestViewerRecovery` and `TestSessionBinding` unchanged | not viable now. Proposal 21 routes operator requests through the R7 Cell API only. |

**False savings.** The subscriber does not retire the terminal adapter. Hosts without AHP, hosts without a terminal channel, and every keystroke-level action still need it, so two adapters must be maintained for every saving counted. None is counted here.

## What a trial would need

- An executed transcript from a real AHP 1.1.0 host, not this fixture, that reproduces the snapshot-without-gap-marker and the replay behaviour. The replay buffer size has to be measured, because the pages do not state it.
- A stated rule from upstream, or a measurement, on whether a session URI may be reused after dispose and whether it persists across host restarts. The incarnation binding is this study's own addition and has to hold against real reuse.
- A per-client read-only grant on the host, or proof that deskd can withhold every write-capable method from a subscriber. AHP 1.1.0 states no read-only permission.
- An owning brief for the operator conversation view, if the capability is wanted.

## Could-not-check

- Executed interoperability with any AHP host, client or SDK. Every AHP observation above is from a fixture.
- GitHub Copilot's AHP support, which the specification does not state.
- Whether the specification's unversioned pages reflect 1.1.0 exactly (see the 0.3.0 example).
- deskd deployment evidence: no cluster or deployed instance was contacted, by rule.
- Byte parity between AHP's terminal channel and the deskd ring, which cannot be measured without byte offsets.
- Verify 6 (`statusgen --consumers` against the delivering commit) runs after delivery.
