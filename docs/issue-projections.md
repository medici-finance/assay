# Issue discovery projections

The issue reader selects a population from the complete typed open-issue listing
before paying trust, comment and label-history reads. Collection stays in the
existing role-bound forge adapter; pure selection lives in
`deskcore/issueflow` through the internal compatibility facade. No cross-invocation
cache, service, new credential or pool is added.

| Caller | Producer | Population and required enrichment |
|---|---|---|
| Worker skill and dispatch runbook | `issueboard issues --projection work-ready` | Unrepresented candidates without excluded/decision/addressed/help-wanted labels. Selected external authors still need current blessing and numeric identity; selected work still needs complete label history. Missing active placeholders retain positive state reads to detect a partial listing. A history hold is AWAIT, never dispatchable. |
| Intake skill | `issueboard issues --projection intake` | All open issues and active closed placeholders, with original trust/quarantine, escalation, addressed-response, label-history and positive closure behavior. `issueboard intake` separately reads local raw intake. |
| Addressed desk inbox | `issueboard issues --projection inbox --to ROLE` | Only the named addressee, selected before trust and comment enrichment; retains complete escalation histories and conservative overflow. Role aliases remain the existing addressee owner's responsibility. |
| Human decision inbox script | `deskinbox discovery REPOS...` | Case-insensitive, space-trimmed union of urgent, needs-decision, question and help wanted, ordered urgency then creation age. This is distinct from the addressed-role population. Selection precedes detail; the script retains its existing detail, positive ruling screen, cards, flow and partial-result exit semantics. |

Projection output declares population, current invocation cutoff, enumeration
completeness and row-level history degradation. It is an observation set, not an
atomic provider snapshot, and has no validity beyond the collecting invocation.
An empty worker result cannot establish intake/inbox idle. Excluded external issues
are absent from the worker projection; full/intake still show their quarantine. Failed complete-list
reads fail the whole issueboard projection; existing row-level history overflow
still degrades conservatively. The human inbox preserves partial output plus exit 2.
Neither observation grants write, claim, admission or executor authority.

## Compatibility and rollback

| Plugin/script and producer | Supported path |
|---|---|
| Older plugin with new producer | Legacy full/default/`issues`/`intake`/`--to` forms remain available, with unchanged tables and exit behavior. |
| New plugin with matching producer | Check `issueboard --version` for `issue-projection-v1` before selecting projected forms. New source is qualified together in this PR; a released pin must contain this capability. |
| New plugin with older producer | Use the documented legacy spellings before discovery, preserving manual readiness checks. Do not send an unsupported selector or retry after a partial projected read. |
| Inbox script with compatible producer | With a nonempty desk-loop identity, auto mode checks `deskinbox --version` for `issue-discovery-v1` before any discovery. It runs exactly one typed listing per requested repository; no legacy label queries run in that arm. `ASSAY_DESKINBOX` selects a pinned executable. |
| Human terminal without a desk-loop identity | Auto refuses with could-not-check before either typed or ambient discovery. Choose explicit `ASSAY_INBOX_READER=legacy` for an ambient `gh` read. Explicit typed mode still requires the canonical App role. |
| Inbox script with absent/older producer | With a nonempty desk-loop identity, auto selects legacy before discovery. `ASSAY_INBOX_READER=typed` instead refuses before any discovery; use it to qualify the migrated arm without broad reads. |
| Explicit rollback | `ASSAY_INBOX_READER=legacy` restores shell label discovery. Restore the previous plugin and producer pins together for worker/intake. No live pin, installation or executor switch is performed here. |

Typed discovery reads with the session’s minted App identity; the shell’s existing
per-item detail and trust-screen reads use the operator’s ambient `gh` identity.
Those identities can see different repositories: failures stay partial, and the
operator can select `ASSAY_INBOX_READER=legacy` before discovery. Typed stderr
retains effective-configuration and coverage diagnostics as well as read failures.

Typed rows must name a requested repository and carry the documented field types
before they can drive detail reads. The existing trust screen still judges every
row; discovery supplies no author or ruling authority.

Never fall back after a compatible producer starts: permission errors, malformed
output and page-cap overflow remain incomplete observations. The existing typed
reader's bounded serial fallback is used; no unsupported batching API is invented.
Its per-process caps do not coordinate independent processes or guarantee fleet quota.

## Remaining broad readers and acceptance holds

The default full board, `tools/desk/README.md` operator recipe and independently
selected legacy compatibility paths remain supported broad readers. Deskboard's
intake-depth note correctly names the separate local `issueboard intake` read;
dispatch/stalled/health remain their own board populations and are not switched to
a narrow worker result. Independent watcher health, all trust/edit checks, audit,
budget/breaker/admission controls and consequential rechecks remain required.

Both actual mains use the shared `PerfRunMeasured` recorder. The real parser
selects immutable context before effects; compiled operation names keep private
argv out of measurement labels. Explicit invocation-owned observers reach the
existing native forge constructors. No ambient measurement setter is added.

With local telemetry consent and a selected profile, these callers emit the
canonical perf-v3 schema from desktools-v2/63–65. An unselected profile keeps the
legacy recorder path; consent off creates no record or optional cost selection.
Qualified GraphQL cost uses the same provider operation and its actual scalar
metadata, never a shared quota gauge or an extra request. Provider/child intervals
are not added to process wall time.

Issueboard's own native request inventory is covered. Inbox discovery and table
are native list-only modes with complete own-request coverage. Walk and HTML
observe native list/body reads but retain the legacy raw comment reader: its
pagination differs from the typed comment API, so changing it here would change
the existing bound. Those modes explicitly retain missing request coverage rather
than reporting raw comment traffic as measured zero. Credential-minter and other
subprocess work remains separately owned; parent measurements cannot prove full
child coverage or fleet cost.

Local caller flows exercise the actual native transport, writer, mixed history
reader and reducer, including consent off, per-invocation context isolation,
metadata failure, response parity and the raw-comment gap. Shared dependencies
remain subject to their own review and human acceptance. The separate
desk-tools/38 verification prerequisite is retained: source tests here do not
certify it or authorize runtime activation, releases, installations or pin changes.

Flow-only shell modes (`--flow`, including `--html`) read existing flow emitters and perform no issue discovery, producer capability probe or issue query. They therefore need no loop identity or reader selection. Shell discovery modes return 6 before any read when auto has no loop identity; select `ASSAY_INBOX_READER=legacy` explicitly for ambient discovery.


## Repository-scoped reader setup

Each issueboard collection resolves one authenticated, wrapped reader for each
repository it visits. Full, work-ready, intake and addressed-inbox views all use
that same collection path. The reader owns only the existing read operations;
selection and classification remain with their existing policy owners.

The reader shares client and credential setup within that repository's current
invocation. No observation survives that repository's current collection, crosses
repository boundaries, or grants success to a later invocation. There is no
process-global client. Trust, label-history and escalation-comment reads of many
issues may share the bounded reads described under "Reads shared by many issues";
every issue retains its own answer. Positive closure reads retain their
existing typed batch contract. Outbound checks,
transport errors, pagination caps, quarantine and row-level degradation retain
their existing behavior. An expired or rejected credential stays a read failure;
there is no alternate identity or transparent retry path.

This follows the already-delivered desk-tools/42 projections. The older full
forms and the compatibility/rollback matrix above remain applicable. No selector,
capability, credential owner, service, runtime store, release or consumer pin is
added. Deskinbox and statusgen's separate online deskread bridge remain unchanged;
the pure issueflow selection contract is unchanged for future library consumers.

`TestCollectionScopedReader` checks repository setup counts, ordered provider
reads and fresh collection across two actual invocations of all four views.
`TestCollectionResolutionFailureIsFresh` rejects reuse after a later resolution
failure. Their fixture also runs against the immutable pre-change source; the
setup-count assertion fails there. Existing projection, trust, identity,
escalation, closure and actual-recorder tests remain in place.

The requested perf-v4 before/after qualification is pending the canonical codec
and producer. The baseline source is
`116a2f1494fca6c97209f10883861467f729216d`; that source has perf-v3 integration
but no perf-v4 codec or producer. The merged perf-v4 transition design is not a
shipped producer. Resolver-count regressions are not perf-v4 measurements or a
production latency/CPU/quota savings estimate. No v3 record is relabeled, no
second recorder is introduced, and this source qualification grants no new
collection consent or operational activation.


The matched synthetic fixture has fourteen repositories, one populated. Per
invocation, the pre-change and candidate setup counts are:

| View | Resolutions before | Resolutions after | Provider operations, both |
|---|---:|---:|---:|
| Full | 22 | 14 | 22 |
| Work-ready | 18 | 14 | 18 |
| Intake | 22 | 14 | 22 |
| Addressed inbox | 15 | 14 | 15 |

Each variant runs twice and repeats its ordered provider operations. These counts
include empty repositories and depend on the fixture's population. They do not
measure elapsed time, process startup, token-mint subprocesses, provider latency,
GraphQL points or production savings. Credential resolution may itself reuse an
existing custody token; fewer resolutions do not imply fewer minted credentials.

## Shared addressed policy and handoff observations

Ordinary statusgen scanning now calls the same public candidate owner as the
reader projections. An intentional `to:<role>` stamp stays in the receiving
inbox; it creates or reactivates no ordinary scan placeholder. Existing
projections are retained without manufacturing closure or resolution. Conflicting
or empty addressees are explicitly held out of ordinary scan/work-ready selection.
Historical role spelling remains case-insensitive and independent of today's
roster; current write-side roster and trust gates are unchanged. Full/intake
remain the supported broad views, including their legacy classifications.

The worker's addressed-board ordering also uses this owner. This extraction
does not make the label-less STATUS.md board into a live issue inbox, change
legacy foreign-addressed board ordering, or arm successor discovery: that is
verification-handoff/04. The versioned companion assessment is described in
[verification-handoff-v1](../spec/verification-handoff-v1.md); ordinary bugs remain
discoverable without a mandatory `to:intake` stamp.

## Positive state reads for absent placeholders

The full/intake collection still positively reads every absent active
placeholder before proposing retirement. Listing absence is never closure.
For an explicitly capable wrapped GitHub reader, up to twenty issue numbers
share one fixed, read-only GraphQL document. Every alias must return its exact
requested number, a known open/closed state and a present title. Missing/null
aliases, changed identities, unknown states, transport errors and any GraphQL
error beside otherwise valid data fail the sweep. No partial retirement table
is published and a failed batch never retries through another identity/path.

The credential-free positive-state adapter lives in `forgeread/adapters/github`;
the desk composition supplies only its typed issue-state read through the
original authenticated transport. Repository admission, outbound decorators,
the CI read-only wrapper and invocation-owned request observers remain in place.
Unknown decorators and other providers retain their original `GetIssue` reads;
one remaining issue retains the original REST read. Duplicate local placeholder
identities retain separate serial reads rather than borrowing one observation. No observation survives the
repository's current invocation. A chunk may read up to twenty independent
positive states before an open issue is detected; no later chunk is read after
that refusal. This read batching grants no write, admission or lifecycle power.

Trust, comment and label histories are planned apart from it (next section), with
their numeric actor/edit checks, completeness rules and hard bounds unchanged. Earlier projection
selection and repository-scoped client reuse remain unchanged. The state adapter
does not move authenticated adapters or credentials into statusgen; its online
read boundary remains `deskread`, with pure/offline contracts linked in-process.

`TestPositiveStateBatchNativeParity` exercises the actual wrapped native
transport, including the CI read-only wrapper, across zero, one, twenty-one and
ninety-five absent placeholders. It preserves exact output, re-observes the next
invocation and rejects null/missing/changed/errored state data without a fallback
or partial table. `TestPositiveIssueStatesScopeAndObserver` verifies admitted
repository refusal before sends and native request-observer parity. Shared
adapter tests cover bounded batches, positive identity and envelope failures.

The canonical desk `positive-state-mutations.json` and shared adapter
`issuestates-mutations.json` harnesses each have a distinct control, with seven
mutants in total for envelope errors, identity, batch bounds, request regression,
repository scope, unknown wrapper guards and live-issue misclassification. It is local qualification;
it does not claim enforcement by an unmodified CI truth-suite matrix.

## Reads shared by many issues

Three facts are not in the listing: the trust events of an untrusted author's
issue, the comments of a decision-owed or addressed issue, and the label history
of un-briefed work. On the explicitly capable GitHub composition the board plans
these from the listing and asks for many issues at once, each time with one fixed,
read-only GraphQL document: up to 100 issues for trust, 50 for
comments and 25 for label histories. The trust of all selected issues is read while the
board plans, before any row is judged, because it decides what else is read. The rows are
then judged one by one in the order of the listing, and a shared read of comments or
label histories is sent only when the first of its issues is reached.
An unknown decorator, another provider (GitLab included), and a listing that names
an issue twice keep the single reads. Nothing is kept for another repository or
invocation.

Comments and label histories of an untrusted author's issue are planned only
after its trust answer blesses it. Nothing more is read of a quarantined issue.

A shared answer is used only for an issue that it gives whole. The
answer must name the number that was asked for. The answers for trust and label
histories must also name the repository; the comment query is bound to it by the
request alone. An issue is read by itself, with the original
operation, when its alias is missing, null or in error, when its list goes on
after the page, when an actor is not fully described, or, for label histories,
when the issue's timeline has more than 2,000 entries or when a label was changed
after the event. The REST read gives up after 4,000 entries and the row is then
held as could-not-check, which a shared query for label events alone would not
show.

Label histories have a cap of their own. Asked by an app, GitHub puts at most 310
events into one timeline field of an answer, over all of its issues together. It
leaves the others out with HTTP 200, no error and no next page, and its counts are cut
too (observed on 1 January 2027, when ten issues lost the hold of a removed
`needs-decision` that way). So the board asks for 25 issues at a time, and an answer
with 250 or more label events is not used: each half of its issues is asked for again. As a second check the events of
an issue, one after the other, must lead to the labels that the listing gives for it,
and no events of an issue without labels prove nothing. Where that fails, the issue is
read by itself. Every shared query for label events obeys the same rule
(`internal/deskkit/labelscut.go`), also the records of `deskread` and the batch of
verifier attestations. The board says on stderr how many label histories it read by
themselves, and why. Single reads of trust or comments are not in that count.

As to labels: the shared query gives a label's name of today, and only the
REST history has the name that it had then. So the saving depends on labels that
are not edited. In a repository where every label was edited after its events,
almost every label history is a single read again, with the same answer. How often
live labels are in that state has not been measured. Comments are the exception to
one page: each thread keeps its own cursor, the original 100-comment pages and the
twenty-page bound. A history still open at that cap leaves only its row
incomplete, with the original conservative escalation behavior.

A shared query without a usable answer is halved and asked again, and after a
bounded number of misses the rest are single reads. An error is therefore always
about one issue, and fails or marks the board as it did when each issue was read by
itself. There are two limits:

- When the forge says to wait (a secondary rate limit, or a 429 that does not say that the allowance is used up), the board stops
  there with could-not-check. It does not go on with single reads, which would be
  many times the requests that were just refused. The forge says so with HTTP 403 or
  429, or in the body of an answer with HTTP 200, and both count.
- When the hourly allowance for GraphQL is used up, a board that needs trust or
  comments stops in the same way, because their single reads use the same allowance.
  Label histories go on as REST reads, which have an allowance of their own.

One answer can have several errors. Each of them counts, and the word to wait goes before
an allowance that is used up, in whichever order they stand. A limit that a single read
meets inside a batch counts in the same way for all later reads of the batch.

A limit is known by HTTP 429, by a `Retry-After` with HTTP 403, by the type of an
error, or by GitHub's own words for it. A request id with 429 in it, or a repository
named `rate-limiter`, is no limit.

The comment envelope is decoded incrementally by alias and reduced with the same
comment-to-event function as the serial reader. At most one batch of bounded
histories is retained; no aggregate byte limit rejects a combination of
individually valid histories. A repeated or mismatched alias, missing page
provenance, a GraphQL error beside data, truncated or trailing JSON and a cancelled
transport each spoil that query as a whole, and it is halved. The existing
request/credential/observer path owns every send and same-operation optional cost
observation; no parallel client is introduced. Malformed, truncated or trailing wire
data retains failed cost coverage. A complete valid query response may retain its
actual scalar cost even when its business observation is refused; no clean metadata
envelope hides a wire failure.

Full, intake, work-ready and inbox still select their original populations. This
introduces no recorder migration, profile/consent change, release, installation or
consumer pin.

The listing itself is walked by GitHub's cursor, or by page number in pages that
overlap, so an issue that closes during the walk hides no other
([forgeread](../forgeread/README.md)).

The issueboard history-batch tests plant both default and addressed-inbox callers;
`TestReadAhead*` hold every view to the board of single reads, to its number of
requests, and to the rules above;
the native adapter controls cover per-thread pagination, near-limit histories,
row-local overflow, identity/provenance faults, unknown wrappers and actual
request/cost observation. The canonical local mutation specification is
`tools/desk/cmd/issueboard/history-mutations.json`; it is not CI-matrix enforcement.
