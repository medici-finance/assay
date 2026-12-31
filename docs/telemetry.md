# Telemetry: the tools send none

No tool in this repository sends telemetry. The desk tools can keep a performance log on your own
disk; it is off unless you switch it on, and this page describes it.

**The flag `--telemetry` of statusgen is gone**, with `--telemetry-dry-run`. It built a counts-only payload,
`telemetry-v1`, for a receiver that never existed, so nothing was ever sent. Nothing replaces it:
statusgen reports nothing about its use, and `ASSAY_TELEMETRY` does nothing for it.

## The assay.guide website is a separate surface

The privacy policy at [assay.guide/privacy](https://assay.guide/privacy/) covers people who
visit the website. It does not describe the open-source tools in this repository; this
document does. The two are kept apart because they collect different things:

- **Website visitor data** is whatever the website itself receives from a browser visit. The
  website's own policy states it.
- **Open-source CLI and container runtime data** is described here. `statusgen`, the desk
  tools under `tools/desk/`, `deskd`, and the container images built from this repository
  send no telemetry and no repository content to assay.guide. The local performance records
  described below have no sender at all.

These tools do talk to the forge you point them at (GitHub, or GitLab for the GitLab
commands), because reading and writing issues, pull requests and repository content there is
their job. The forge is not the only place data goes. Data, including repository content,
also leaves your machine in these cases:

- **The model endpoint.** A desk session is an AI agent session. `cellctl`, which launches
  desks, points the agent at the model provider you select (for example
  `https://api.anthropic.com`, or the preset base URL of another provider in
  `tools/desk/cmd/cellctl/provider.go`). The agent sends its prompts there, and those prompts
  include the repository content it reads. Your configuration and that provider's terms
  govern what it receives; this document does not.
- **The agent CLI and its own telemetry.** The desk container image does not contain the
  agent CLI. It ships an installer, `install-agent-cli` (`containers/base/Dockerfile`), that
  you run on first use to download the CLI from the npm registry into the persistent `/work`
  volume. That CLI is third-party software and may send its own telemetry to its vendor.
  Assay does not configure or turn off that telemetry; the CLI vendor's terms and settings
  govern it.
- **The module download before a run.** `statusgen verifyrun` downloads the Go modules that the
  commit's `go.mod` files name, unless `--module-cache <dir>` gives a cache or `GOPROXY=off` is set.
  It asks the proxy and the checksum database that the host's Go settings name, by default
  `proxy.golang.org` and `sum.golang.org`.

None of these goes to assay.guide.

One command fetches a file from the website by default: `deskgitlab`, when it sets up
avatars for a GitLab role fleet, downloads the public role icons from
`https://assay.guide/assets/app-icon-<role>.png`. That is an ordinary file download. It
carries no repository content and no telemetry, but like any web request it reaches the
website's server. Pass `--avatars-dir <dir>` to use local icons, or `--no-avatars` to skip
avatars, and the command makes no request to assay.guide.

## Desk-tools: the local perf history

The desk tools (`tools/desk/`) keep a **local-only** performance log. With `ASSAY_TELEMETRY=1`
exported, the 67 operational desk commands each append one `perf-v2` record per completed
invocation to `~/.config/assay/perf/<YYYY-MM-DD>.jsonl`; `deskboot` boot steps and `cellctl desk` launch steps still append the legacy `perf-v1`
record. `deskperf report` and
`deskperf boot` read both back (see [Two schemas](#two-schemas-perf-v1-and-perf-v2)).
Day files are kept for 7 UTC days and pruned on write. With the variable unset — or set to
anything other than exactly `1` — nothing is created: no directory, no file, no install id.

It sends nothing. No file that implements it opens a network connection, and there is no
endpoint or sender for it anywhere. That is why **one** switch is enough: this log is a file on
your own disk, and a user who never opted in gets nothing new. **Anything that sends needs two
switches**, so that no inherited environment can cause a *send*: a future sender for these records
needs its own explicit flag in addition to `ASSAY_TELEMETRY=1`.

A `perf-v1` record — the legacy schema, frozen: its fields and their meanings never change, and
history already on disk is never reinterpreted — carries exactly these fields and no field
capable of holding free text:

| Field | Type | Meaning |
|-------|------|---------|
| `schema` | string | Record schema version, `perf-v1`. Adding any field bumps it (perf-v2 is that bump). |
| `ts` | string | UTC timestamp, second resolution. |
| `tool` | string | The desk tool's canonical key from a compiled-in roster; anything else is `other`. |
| `verb` | string | The tool's own registered subcommand, or `other`; a boot step is `step:<name>` from `deskboot`'s compiled step list, and a `cellctl desk` launch phase is `step:launch-<phase>` from `cellctl`'s compiled launch-step list (else `step:other`). Never argv text. |
| `role` | string | `$DESK_LOOP` mapped onto the compiled loop-name roster; unset or unknown is `none`. |
| `wallMs` | int | Wall-clock duration of the invocation (from the wrapper's own start) or of the boot/launch step. |
| `cpuMs` | int, optional | Process user+system CPU; **omitted** where it cannot be measured (Windows, boot steps), so "unmeasured" never reads as zero. |
| `exit` | int | The verb's exit code. |
| `result` | string | The exit code mapped onto a fixed word (`ok`, `disabled`, `refused`, `unverifiable`); never the input. |
| `childProcs` | int | Child process attempts through `deskkit.Run`, `RunProcess` or `OutputProcess`, including failed starts. |
| `childWallMs` | int | The summed wall time of those counted attempts; overlapping children are not elapsed workflow time. |
| `forgeCalls` | int | HTTP attempts reaching the forge client's leaf counting transport, including failures, retries and 304 responses; local refusals are excluded. Requests are not GraphQL quota points. |
| `sourceSHA` | string | The binary's build stamp when it is hex, else `unpinned`. |
| `install` | string | 32 random hex characters minted once per state directory. Identifies nothing but the install. |

`childProcs` and `forgeCalls` count only what passes through those two shared seams, so
they are lower bounds, not totals. A verb that starts its own children or makes its own
HTTP calls outside them is not counted. The known cases: `deskboot` starts its boot-step
children through its own runner; `desktoken`'s token mint and `deskpost`'s posts use their
own direct HTTP client; and other command-specific direct transports remain outside this inventory. A `0` from those tools means "not counted", not "none made".

### Review workflow attribution and coverage

`deskboard` records the parsed operation, preserving canonical aliases (`todo`, `next`
and `next-up` map to `dispatch`). Output flags are not operations. `issueboard` records
`board`, `issues` or `intake` from its selected handler, including the default board.
The deskboard Cobra adapter keeps help/version and parse refusals outside its
recording callback (no sample); the other adapters retain allowlisted spellings or
`other` for early rejection. A failed operation still carries its selected operation
and original exit. No parser is duplicated to obtain attribution.

`deskdispatch` records `dispatch:worker`, `dispatch:worker-objective`, `dispatch:review`
or `dispatch:verifier`, and the corresponding `stamp-only:<kit>` constants. Kit comes
from the existing parser (default `worker`), with its existing case/space normalization;
it never comes from session role or an item key. Unknown kit/arguments remain `other`.
These are additive values of the existing `verb` string, not new perf-v1 fields. Existing
`deskperf` readers decode and display them unchanged; legacy rows are not reclassified.
The current dispatch CLI port must keep these handler calls when it changes adapters.

| Three-tool inventory | Coverage and boundary |
|---|---|
| `deskboard` statusgen version, gate-score and next-up launches | `OutputProcess` observes all four source sites without trimming bytes, replacing stderr, changing environment or wrapping the original error. |
| `deskdispatch` claim, worktree, roster and Git children | Existing `Run` delegates to `RunProcess` once; local argv/trace/redaction and error causes stay with the existing runner. |
| Shared role minter, verifier Git, run-key/dispatch-ref Git, lifecycle hooks and optional content/risk/advisor callouts | Raw process observers retain each owner's cancellation, process-group cleanup, streams, environment and refusals. All callers of these shared helpers gain counters. |
| `issueboard` direct children | None in the command package; shared helpers above still apply. |
| Resolved GitHub REST/GraphQL, GitHub diff, GitLab SDK | Existing counter; the GitHub conditional wrapper counts at its delegated leaf. A request refused locally by the board quota floor costs zero HTTP attempts. A validated 304 still counts one attempt. |
| Shared account-liveness and visibility reads | Copy the existing client with a counting transport, preserving its redirect/timeout policy and caller-owned client. |
| External claim scripts, statusgen, token minter and hooks' own descendants/HTTP | Not recursively instrumented by the parent. Their child counts/CPU/requests remain unknown unless independently measured. |
| Other command-specific runners, preflight/migration/lock-holder inspection, direct mint/post HTTP | Outside these three tools' direct inventory; existing lower-bound semantics remain. This change is not fleet-wide complete coverage. |

`cpuMs` measures only the current process; descendant and inclusive CPU are unavailable
in perf-v1. Do not add child `cpuMs` to a parent's inclusive measurement. Do not add
`childWallMs` to `wallMs`, or sum overlapping invocation wall times as elapsed time.
The record carries neither endpoint/retry/304 breakdown nor GraphQL quota points;
those distinctions remain unknown in this dataset, even though every delegated attempt
is counted. The qualification fixtures can observe these distinctions independently.
Performance-collection/01–02 own richer coverage, correlation and quota events. No new
collection consent, sender, spool, sink or listener is enabled here; the one schema expansion
is the versioned `perf-v2` record below, and it adds no consent or sender either.

### Two schemas: perf-v1 and perf-v2

Since desktools-v2/61, `deskkit.PerfRun` — the wrapper around every operational desk
command — writes `perf-v2`. Boot and launch step records keep writing
`perf-v1`. Both live in the same day files; a reader groups by `schema` and never merges the
two, because their `wallMs` is measured over different boundaries. A `perf-v2` record carries
exactly these fields:

| Field | Type | Meaning |
|-------|------|---------|
| `schema` | string | `perf-v2`. |
| `ts`, `tool`, `verb`, `role`, `exit`, `result`, `sourceSHA`, `install` | | As in perf-v1, and every label (`tool`, `verb`, `role`) also passes perfrec's label gate — lower-case, at most 64 characters, roster-shaped — or is recorded as `other`. |
| `boundary` | string | Where the measurement starts: `process-init` (the default: a mark taken while the shared `perfrec` package initialises, before any importer's initialisers and before `main`) or `caller` (a mark a caller took itself). |
| `wallMs` | int | Wall time from the boundary mark to the end of the measured work. Executable load, Go runtime start-up and the standard-library initialisers `perfrec` imports precede a `process-init` mark and are NOT included; writing the record (encoding, install-id read, prune, append) follows the end and is NOT included. A verb's configuration echo and activation checks in `main` ARE included. Whole-executable elapsed time is a separate benchmark, never this field. |
| `cpu` | string | CPU coverage state: `measured` (`cpuMs` present), `unsupported` (the platform has no reader, e.g. Windows), `failed` (a read failed, or the clock went backwards), `missing` (the switch was off when the process started, so no start sample exists). Only `measured` carries a number. |
| `cpuMs` | int, only when `cpu` is `measured` | This process's user+system CPU over the SAME interval as `wallMs`: the start sample is read with the boundary's wall reading and the end sample right after the end wall reading. Own process only; descendants are never included. |
| `counters` | object | Each counter that was measured, with its count (a measured zero is `0`). |
| `unavailable` | array | Each counter that was NOT measured, in roster order. `counters` and `unavailable` together list every roster counter exactly once, so "not observed" never reads as zero. |
| `phases` | array of `{name, n, ms}` | Timed phases from the tool's own fixed roster (at most 16 names; any other name is `other`): instance count and summed ms per name. Empty when the tool times none. `deskread` times none and records here why a read failed: `reason:<word>` from a fixed list (`cmd/deskread/perfreason.go`), with `n` the number of items it stood for. |
| `phaseOverlap` | bool | A phase started while another was open: the phase ms then overlap and must not be summed against `wallMs`. |

A release build writes `perf-v5` instead: the `perf-v2` record above, every field and meaning
unchanged, plus the release tag the binary was stamped with. `perf-v2`'s field set is frozen,
so the tag is a new schema rather than a new `perf-v2` key, and a reader that predates it
skips a `perf-v5` line as an unknown schema rather than misreading it. A `perf-v5` record
carries exactly the `perf-v2` fields, with `schema` `perf-v5`, and:

| Field | Type | Meaning |
|-------|------|---------|
| `releaseTag` | string, required | The binary's own release stamp (`deskkit.ReleaseTag`), only when it has a release tag's shape: `vX.Y.Z`, its hotfix form `vX.Y.Z+hotfix-<12 hex>`, or a historical per-artifact tag such as `statusgen/v0.8.0` (`perfrec.ReleasePattern`). |

A dev or unstamped build, or a stamp of any other shape, writes the unchanged `perf-v2`
record with no tag: the tag is never derived from `sourceSHA`. Readers treat `perf-v5` as a
member of the `perf-v2` group (same boundary, same counters, never a separate group), and
the codec refuses `releaseTag` on any other schema and a `perf-v5` line without a valid one.

The counter roster is closed: `subprocess` and `subprocessMs` (child process attempts through
the shared runners, and their summed inclusive wall), `http` (HTTP attempts reaching the
counting transport), `cacheLookup`, `cacheHit`, `cacheMiss`, `cacheRefresh` (a shared cache's
outcomes), and `waitShared`, `waitFailed`, `waitAbandon` (a coalesced waiter that received a
shared result, received the leader's failure, or gave up). `PerfRun` measures `subprocess`,
`subprocessMs` and `http` through the same seams and with the same lower-bound meaning as
perf-v1's `childProcs`, `childWallMs` and `forgeCalls`, and the cache and waiter counters at the
shared forge reads (`internal/forgereads`). There `cacheHit` is an answer that needed no request
and so is not in `http`; `cacheMiss` went to the forge, conditionally or not; `cacheRefresh` is a
full answer that was stored; `waitShared` is the part of `cacheHit` that waited for another
process's request; `waitFailed` took a recorded rate limit or outage instead of asking; and
`waitAbandon` stopped waiting and read for itself (then also a `cacheMiss`) or was cancelled. A
record from before they were measured lists them as `unavailable`. Measurement adapters only observe an
effect that already happened; none can start a credential, provider, network or process call.

Rules for any reader, enforced by `deskperf`:

- Never add `subprocessMs` or phase `ms` to `wallMs`: both are inclusive, already inside it.
- Never add a step record (`verb` `step:<name>`) to an invocation total: the step is inside a
  `deskboot` or `cellctl` invocation that has its own record. Steps appear only in
  `deskperf boot`.
- A sum of `wallMs` over many records is summed invocation time, not elapsed time: concurrent
  invocations overlap. `deskperf report` labels its perf-v2 total that way.
- A CPU or counter distribution is over the records that MEASURED it; `unavailable`,
  `unsupported`, `failed` and `missing` are coverage to report, never zeros to average in.
- `perf-v1` totals and `perf-v2` totals are not comparable and are reported as separate
  groups; the detailed legacy group retains its original fields and meaning.

`deskperf report` leads with a **command performance** overview (JSON `commands`):
one row per tool, command and timing cohort, largest accumulated invocation costs first.
This exposes `issueboard issues` beside its cheaper projections, without letting frequent cheap commands
dilute the expensive command's median. Rows show count, summed wall, nearest-rank p50/p90/max,
exact outcome counts, own measured CPU and direct HTTP attempts with measured/missing counts.
The overview uses readable durations; JSON retains exact milliseconds. Text durations of
a minute or more omit subsecond detail.
A measured zero differs from unavailable. Legacy CPU is unavailable in this view because
its process-wide total is not a delta over its wrapper interval.

Each timing cohort retains the source record family and declared boundary. Its share uses
only that cohort's total; separate rows do not pool caller intervals, process-initialization
intervals or legacy wrapper intervals. Summed invocation work includes overlapping parent,
child and concurrent runs, so it is neither unique elapsed time nor human time saved. Phases,
subprocess/request durations and non-process service observations are never added to wall.
Workflow filters exclude unattributed old records from this overview; default output carries
no workflow identifiers. V3 identity selection precedes tool filtering, so a conflicting copy
under another tool cannot disappear from the selection. `--top 0` still suppresses the
individual slowest list; the overview is independent of that list. `--by-day` retains its
existing tool-by-day view. The committed command-summary fail-first map is
`tools/desk/cmd/deskperf/command-mutations.json`; from `tools/desk`, run
`go run ./cmd/muhar -j 1 -spec cmd/deskperf/command-mutations.json`. It uses a distinct
count-conservation control and checks verb separation, whole-window identity selection,
exclusion of nested service observations, unfiltered conflict-only detail retention and
filtered unattributed counts. This is local qualification, not a claim
that the map is wired into the truth-suite CI matrix.

The detailed legacy perf-v1 group follows (unchanged lines and JSON `summary`), then a perf-v2 group (JSON `perfV2`) with its boundary and CPU-state counts,
phase-overlap count, per-tool wall and measured-CPU distributions, per-counter
measured/unavailable counts with totals over measured records only, and per-phase
distributions. The `perfrec` module's README documents the recorder API for other
standalone tools.

A forge-calls section follows (JSON `forge`), per tool and per release build (`sourceSHA`,
labelled with its release tag as below):
runs, unavailable runs, total forge calls, calls per run (p50 / p90 / max, nearest rank), each
row's share of all forge calls, and the rate-limit cost — the busiest UTC clock hour's calls
and that hour and the p90 run as a percentage of the 5000-requests-per-hour App budget floor. Unlike
wall time, the forge count is pooled across the two schemas: perf-v1 `forgeCalls` and the
perf-v2 `http` counter are the same seam with the same lower-bound meaning, and a call spends
the budget whichever schema recorded it. Its rules:

- A perf-v2 record whose `http` counter is `unavailable` is an unavailable run: it adds no
  calls and sits in no distribution, and a row with no measured run prints `-`, never `0`.
- `statusgen` wrote records too until it lost its log, and the oldest wrote perf-v1 with
  `forgeCalls` always `0`, meaning "not counted". A `statusgen` perf-v1 record is therefore an
  unavailable run; perf-v1 has no unavailable state of its own.
- Steps are never read (their calls belong to the invocation), and perf-v3 records stay in
  their own section.
- The figures are HTTP attempts, not GraphQL quota points. 5000 requests per hour is the floor
  of an App installation's REST limit (a larger installation gets more), while the counted
  attempts also include GraphQL calls (their own points budget), conditional 304s and other
  forges, and the busiest hour pools every tool whichever installation it ran as. A
  percentage therefore gauges pressure; it is neither a bound on nor a measure of any one
  installation's draw.
- A row is keyed on the record's tool label and build stamp only when they have the roster
  and hex shapes (`perfrec.Label`, `perfrec.SourceSHA`); anything else groups under `other`
  or `unpinned`, so a malformed or planted perf-v1/perf-v2 record cannot put a path, URL or
  control byte into this section. (The older tables on the same report still print the raw
  `tool`.) A negative count reads as unavailable, and sums hold at the int64 maximum instead
  of wrapping.
- A release row stays keyed on the build stamp and is labelled with the release tag its
  `perf-v5` records name: `v1.0.82 (1a43034839)` when they name one tag (JSON
  `releaseTag`), the stamp alone when none of its records names a tag (perf-v1, and perf-v2
  from a dev or unstamped build), and `1a43034839 (tag conflict)` when they name more than
  one (JSON `releaseTagConflict`, no `releaseTag`): the report never picks a tag and never
  derives one from the stamp. A record that names no tag adds no opinion, and two builds
  stamped with the same tag stay two rows. Both JSON fields are omitted when unset; every
  other release-row field is unchanged.

Never recorded while no profile is selected, which is the default: argv, flag values, repo,
PR or issue numbers, branch, path, title, body, error text, session tag, environment values,
hostname, user name, or tokens. A test plants a repo slug, a PR number, a branch, an absolute
path, a session tag and a token-shaped environment value, and asserts none of them appears in
the written bytes.

One setting changes that list. With `ASSAY_TELEMETRY=1` and also
`ASSAY_PERF_PROFILE=workflow` (or `--perf-profile workflow`), a record may carry the
repository, the brief id or issue number, the forge's host name (such as `github.com`),
session, agent and parent ids, and the assigned role. The `tool` profile adds none
of these. Both settings are off by default, and the files stay on the local machine either way. See
[Local perf-v3 profiles](#local-perf-v3-profiles--19-october-2026).

The perf history is not the desk audit ledger and never reads or writes it. It also holds no
agent usage: per-invocation tokens and cost belong to the agent runner's own usage record.

### statusgen writes no record any more

Earlier releases of statusgen appended to the same log. This one writes nothing there. Records from
before stay readable with `deskperf report --tool statusgen` until they are pruned.

### Command coverage

Every operational command under tools/desk/cmd has exactly one optional performance wrapper.
The inventory test maintains two explicit exceptions: deskperf must not measure its own report
reads, and muhar is a developer mutation harness. The review workflow commands select their closed vocabulary from the actual parsed
operation; other commands retain their existing registered vocabularies and fallbacks. User argv, file
paths, subjects, credentials and free-form error messages never enter these records.
On/off does not change exit codes or stdout/stderr; a failed sink cannot fail an operation.
Coverage is terminal observations, not a running-process census: killed or still-running
commands may have no record. Child and forge counters retain the documented lower bounds;
adding wrappers does not make custom runners or HTTP clients counted transports.

## Local perf-v3 profiles — 19 October 2026

The [attributed performance specification](performance-attribution-spec.md) is delivered incrementally by desktools-v2/63–65. The local schema, typed resolver,
writer and mixed reader are implemented in perfrec; CLI/launcher and provider adoption are
separate integrations. The [frozen API and wire contract](../perfrec/V3.md) describes exact
fields, bounds, coverage and examples. Human acceptance remains separate. The preceding field prohibitions remain binding on perf-v1/perf-v2; this section
scopes their future exception to a new schema and explicit workflow profile only.

Existing `ASSAY_TELEMETRY=1` without a selected new profile keeps prior producer behavior.
Explicit tool profile adds bounded v3 measurements without work/session/agent correlation;
workflow profile permits typed qualified **local** brief/issue references, random logical
session/agent IDs, fresh tool invocation and parent IDs, desk role and assigned execution
role. Local workflow data is identifiable, not anonymous. Unknown or invalid context remains
coverage, never guessed identity. No raw argv/path/title/body/error/credential or arbitrary
environment capture is permitted. File permissions and the seven-UTC-day diagnostic window
remain; a writer failure cannot change the tool result. There is no new sender or listener.

V3 also carries own-process forge attempt/timing observations and actual/estimated/unknown
GraphQL points with explicit units and measured sample coverage. Children emit their own
observations; parent inclusive time and child/request time are never summed into elapsed
workflow time. Future perfdata import applies its own explicit workflow consent and
source/epoch aliases before preview or upload; it never forwards raw local work locators or
native harness IDs.

The current [provider adapter coverage](provider-performance.md) records actual sends at
the counted leaf, forwards response bodies without an additional read, and separates
desktoken authentication HTTP. Qualified public-provider queries may select bounded cost
metadata in the same operation. Other schemas retain unknown cost without a probe or
fallback request. Hot-path composition remains explicit; this is not fleet-wide coverage.

The planned v3 contract includes query/cache-service calls as a separate observation boundary:
client logical/transport counts and latency, handler/cache/coalescing work, and actual upstream
provider attempts/cost. Optional opaque diagnostic links can use only a separately admitted
service protocol/transport with workflow consent at both ends; a selected profile alone never
adds headers or forwards raw work/session/agent locators. Shared refresh cost is counted once,
missing server measurements remain unknown, and process CPU cannot be duplicated per handler.

## Local performance-event-v1 records — 1 November 2026

`ASSAY_TELEMETRY=1` **together with an explicitly selected profile** (`--profile tool|workflow`
or `ASSAY_PERFDATA_PROFILE`) now also gates a second record class: pseudonymous local
`performance-event-v1` records written by `perfdata record` into
`<state>/performance-events/`.

- **Not anonymous.** A random source identity links every record of one source. Under the
  workflow profile, work, session and agent locators are replaced by random aliases scoped to a
  source epoch. The alias map stays local and is never part of a record, preview or batch.
  Each epoch's map keeps its keyed-digest secret until the store is removed, after that
  epoch's records are retired, so a reader of the store can test a guessed locator against
  that epoch's aliases until then.
- **Still off by default.** `ASSAY_TELEMETRY=1` alone selects no profile and arms nothing, so
  existing perf-v1 opt-ins do not become consent to this class. With collection
  off, nothing is created.
- **Local only.** No sender, listener or database exists. Retention is the selected policy's age
  cap (initially seven UTC days) and its required byte cap. Every retirement is recorded as
  unsent loss.
- **Fields.** Only the closed field set in [the specification](../spec/performance-event-v1.md)
  is written. Raw argv, paths, titles, bodies, raw errors, credentials and transcripts are never
  written.

Build, consent, loss
envelope and retention details are in [local performance collection](performance-collection.md).
Human acceptance of the field allowlist, loss envelope and writer overhead is pending.
