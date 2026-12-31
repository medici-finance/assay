# Forge service contract

The typed protocol and separately imported client are offline implementation work under forge-neutral/39. Serving, credential custody, source refresh ownership and activation remain their existing owners. This document records no operational adoption.

## Architecture pickup

Continue against source main `214b4c8308b3cc57beed91feccf45e6a03f2eecd`, carrying the published pickup clarification from PR 5413 through genuine merge `3fd78f3b7288f087fb66b320bffb2b8381a59d7a`. Review observation transport maps the existing reviewflow definitions and review-observation-v1 schema; it does not compute classifier rows, candidate selection, eligibility, ready authority or policy approval. The predecessor's design approval is distinct from pending independent verification and this contract's own acceptance issue 5414.

Reuse the forgeread root and mirror identity/observation meanings. Existing operation keys are opaque values from their canonical effect owner; the transport neither mints a competing key nor implements reconciliation. Stdlib encoding/json handles protocol coding and net/http is confined to the separate client. No third-party dependency is added to the stdlib-only module.

The client requires an already-admitted transport and an explicitly supplied trusted endpoint and scope binding. It has no default transport, credential lookup or client-side provider fallback. Redirects, unknown required protocol values and scope widening are refused. Fixture HTTP handlers qualify the wire/client boundary only; they are not a production listener or proof of current provider entitlement.


## Mapping and evidence limits

| Source owner | Transport mapping | Qualification limit |
|---|---|---|
| Existing root OpenIssues envelope | Optional complete legacy issue payload for a bounded issue query | Original parser/frozen behavior is unchanged; no service adoption |
| Actual mirror model at published mapper head `2677323c9bdf81aad1a1e3b4ad4407e0703ee25c`, merged through `442a1145a5a04cb2b80b8764106bb77f80904ca3` | Imported Snapshot/Observation types; existing ScanUpdate structural validation; BodyKnown and nil/empty preservation | No source scan, persistence, entitlement or freshness grant from transport |
| Main-pinned reviewflow and review-observation-v1 | Data-only field/tag mapping with scalar pointers; captured original producer results pass the unchanged classifier oracle | No classifier, lane, policy, candidate or current-input evaluation moves |
| Existing issueboard projection rows | Scope/population provenance, every existing action, quarantine and explicit history degradation | Literal mapping only; listing, trust, closure, history reads and selection remain the producer's responsibility |
| Canonical R2/R4 effect owner | Opaque existing operation key/digest, succeeded/failed/unknown provider outcome, confirmed object reference and separate projection availability | No effect is executed or reconciled; a changed payload is a typed conflict |

`forgeread` cannot import `tools/desk/internal`: the compiler refusal is qualified in a disposable fixture. The public DTO layer maps the existing wire/data contract; it neither imports a giant internal interface nor copies evaluation. The separately imported HTTP client makes one RoundTrip and follows no redirect. Server-handler, logical-client-call and transport-attempt measurements retain different units, and diagnostic links require trusted consent at both ends.

A later read-only handler must derive authenticated caller/admission/epochs independently of these request claims and compose the canonical refresh/store/source owners. No client-side source fallback is supplied. The current base mirror source does not establish complete review/check populations; review-dependent serving and full tool-cutover parity remain held until their actual qualified enrichment and existing gates. Root OpenIssues consumers also require CreatedAt/URL values absent from the present mirror model; no zero values are manufactured to claim parity.

## Read-through metadata

The unqualified mirror-query handler can compose the existing signed-grant
verifier, admitted source and canonical PostgreSQL refresh gate. It opens only
the explicitly selected restricted runtime login and rechecks the current
caller against the protected authority after response encoding. The preparation
has no listener. The authority producer and transport still need their qualified
launch profile for a served deployment.

The explicit `postgres-mirror-snapshot-v1` profile identifies a snapshot by
its scoped SQL version and original complete-observation time. It does not
generate a provider revision, progress token, or ordering claim. A query with
a minimum progress token holds unavailable. A complete snapshot that exceeds
the wire's record or byte ceilings also holds unavailable without a successful
partial prefix.

Unfulfilled reads and receipt lookups can carry explicit nullable retry advice from
the shared owner's qualified floor. The SDK preserves that timestamp and makes no
automatic retry or provider call. Null is unknown advice, not immediate eligibility.
Create effects, fulfilled results and permission holds carry no retry/cache advice.

An authorized original mirror snapshot can supply data-free cached coverage, its
evaluation instant, elapsed whole milliseconds since LastComplete (or explicit null
when unknown/unrepresentable), and original source provenance when known. The
pure mirror evaluator from the genuinely consumed published coordinator head
`836f586e72e2d161a83d94d52d2845b08d4c2bbd` checks coverage/freshness consistency;
transport neither stamps a new observation time nor grants current authorization.
Minimum-token failure remains independent of age, so older progress can have fresh
cached coverage. A permission reason requires the stripped permission state.

Loopback fixtures cover a healthy cold fill, shared fixture cooldown across two
clients, original cached age/provenance, cold source failure, unavailable service,
permission stripping and recovery. These are wire/client proofs. Actual shared
gate ownership, SQL persistence, provider pacing and authenticated serving remain
with their existing owners.

## The live copy server and its first reader (off by default, unqualified)

`tools/desk/cmd/forgeserve` runs the page handler above for one GitHub repository's
issues on one owner-only local socket. `deskmonitor inbound --live-copy PATH` is its
first reader. Neither changes anything until an operator writes both files below, and
nothing in this repository writes them or starts the server.

This is composition and test evidence. It is not permission to serve: the caller
authority's operational profile, the retention ruling for private rows after access is
lost, and acceptance of read-only serving are open human decisions (forge-neutral/57,
/37 and /56).

What the server needs, each supplied by its existing owner:

- a running `forge-local-authority-v1` producer. The server reads its public bootstrap
  record and asks it for current state on every read. It holds no signing key;
- a database an operator has migrated, granted and provisioned (forge-neutral/55), over
  TLS, with the restricted runtime login. The role check needs PostgreSQL 17 or later;
- an owner-only file with a read-only installation token. The file is read again for
  each request, so a renewed token takes effect at once and removing the file blocks
  stored rows as well as new reads;
- a `forge-serve-config-v1` file. Every field is required and unknown fields refuse.
  `tools/desk/internal/forgeservice/serve/config.go` is the field list.

The reader's `forge-live-copy-v1` file:

```json
{"schema": "forge-live-copy-v1", "repositories": [{
  "repository": "example-org/tracker",
  "socket": "/run/example/forge.sock",
  "grantSocket": "/authority-grant/grant.sock",
  "maxAgeMs": 60000,
  "timeoutMs": 45000}]}
```

Rules a reader can rely on:

- A repository in the file is read only from the server. An outage, a partial walk, an
  answer older than `maxAgeMs` or a withdrawn grant is a failed read, never a direct read
  and never an empty list. A repository not in the file is read directly, as before.
- The age of the copy, and of the last check for deleted issues, is printed on stderr.
  stdout is unchanged.
- The first walk lists open issues only, without bodies, a hundred to a request. It is
  complete only when the rows add up to the total GitHub reports on every page. A walk of
  more than one page then takes one more request, for everything updated since it began, so
  that one issue closing while another reopens is seen too. If more than a hundred issues
  were, as in a bulk edit, that check is asked for twice and both answers must be the same.
  If the rows still do not add up, or the two differ, the walk starts over, at most three
  times and within the refresh's request budget; a list that never settles is a failed read.
- A later refresh asks for issues of either state updated since the start of the last walk,
  which is how a close is seen. It sends no ETag: GitHub honours one only for the exact
  token that fetched it, so a validator would stop working at each token renewal.
- An issue deleted or moved to another repository leaves the list within the caller
  policy's `FullInventoryInterval` plus the reader's `maxAgeMs`. The server refuses a policy
  with more than 15 minutes between full walks.
- The database profile's `reservations` value is a lifetime count of forge requests for the
  source (a rule of forge-neutral/54: it never resets, and nothing at run time prunes it).
  The server prints what is left when it starts, and an unavailable answer tells the reader
  what is left. At 0 the source stops.

What stops a source for good. After any of these no refresh starts, waiting and restarting
change nothing, and direct reads are not affected. The reader's message then says that an
operator must act and why, and the server prints a `STOPPED` line when it starts:

- one answer from GitHub that limits requests without a usable time to ask again. That is a
  403 or 429 with no `Retry-After` and no used-up quota, and an ordinary "Resource not
  accessible by integration" is one. It is also any answer, a 200 or a 503 included, whose
  `Retry-After` cannot be read or is a date already past, or whose used-up quota gives no
  readable reset time or one more than an hour past. The rule is forge-neutral/53's and
  /54's: unknown retry timing holds;
- a forge request whose outcome was never recorded, because the server was killed, or was
  stopped while its database was away. While the server runs it keeps trying to record the
  outcome, so a database restart or an answer slower than the refresh may take only costs
  the reads in between. A clean stop waits up to five seconds for it;
- the lifetime count at 0;
- a refresh that ended with its request count in doubt for any other reason. One redirect
  from GitHub is such a reason: the server follows none, and does not count it as an answer.

A used-up quota with a reset time only pauses the source. The wait is counted on GitHub's
clock, from the `Date` of the same answer, so a clock here that is ahead cannot cut it short.
When the
stated second has already begun and the quota is still used up, the server waits as long as
that second is past, plus one more, and asks again.

There is no repair command. After finding the cause, an operator provisions a new source and
admission identity for the repository (`DB.ProvisionRefresh`) and issues the caller
authority's launch policy for them. That is a new, empty copy with a new allowance.

`limits.maxRecords` and `limits.maxBytes` also end refreshes, but raising them and starting
the server again is enough. They count every issue the copy ever held: a closed or deleted
issue keeps its row. Set `maxRecords` above the number of issues the repository will ever
have, not above the number open today. The server prints how full the copy is when it starts.

Known limits:

- GitHub only. GitLab stamps carry fractions of a second that the copy does not keep in
  GitLab's own spelling.
- The copy holds open issues, and closed ones only if they closed while it was kept. It
  names itself `postgres-mirror-open-issues-v1`; a reader that needs every closed issue
  cannot use it. It holds no body, label, creation time or page link.
- At most 9,900 open issues: a refresh takes no more than 100 requests, one of them the
  check at the end. Just after a bulk edit the check takes more, so the limit is lower then.
- The server's clock must not be behind GitHub's, nor more than an hour ahead of it. More
  than an hour ahead, one answer can list a closed issue and leave out an open one, if they
  swap in the second of the newest update during a walk of more than one page; the next
  refresh corrects it. With a clock that is behind, an issue whose update time is later than the server's clock fails the read, and the message says
  so. A direct read has no such
  rule. It passes when the clock has caught up and the refresh cooldown is over.
- An update time that goes back fails each full walk that lists the issue, and the message
  says that the list contradicts the copy. It passes when the issue is next updated. This has
  not been seen on GitHub.
- The issue query is checked against GitHub's published GraphQL schema and a fake forge. It
  has not been run against GitHub.
- The server answers eight reads at a time and queues the rest: every reader waiting on a
  refresh polls one locked database row, so more at once makes the refresh slower.
- When the caller authority or the database is too slow to prove access in time, the
  answer is a refusal that reads as `permission`. No row is released either way.
- `maxAgeMs` counts from the read of the forge, so it must also cover the time to store the
  rows and page them out.
