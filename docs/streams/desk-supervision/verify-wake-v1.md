# verify-wake-v1 — verification wake receipts

Status: implemented (desk-supervision/16; join keys and the required failure receipt, desk-supervision/27). Scheduling evidence only — a receipt can never grant
`verified`/`done`, satisfy acceptance, or authorize a write. The per-item claim and the
reviewer/verifier identity gates remain the barriers a receipt sits beside.

## Why

A verifier run that ends `verify-fail` or `blocked` was re-listed as a DISPATCH candidate every
plan and re-run every pass, reproducing the identical non-verdict, even when nothing its outcome
depends on had changed. A **wake receipt** keeps that failure VISIBLE while making the next
expensive run depend on a CHECKABLE change: it records what was observed, the inputs it was
observed against, the class of blocker, and the condition that must change before re-running is
worth a verifier slot.

This governs **failed/blocked retries only**. A `verified` outcome whose flip is stuck is the
stuck-flip lane's concern; a longitudinal `blocked-until:` window and an online verify lane keep
their existing buckets.

## Where it lives

A receipt is a **versioned extension of the verify-outcome record** — since #882
(desk-supervision/24) one NEW file per outcome under `docs/streams/verify-outcomes/<stream>/`,
named by `RecordName(content)`; before that, one appended line in the shared
`docs/streams/verify-outcomes.jsonl` (still read, unioned in, for as long as that log is not yet
retired — see desk-supervision/24's Task step 8). Either shape's content is exactly the legacy row
(`ts`, `brief`, `outcome`, `sha`) plus these additive keys, so:

- an older reader ignores unknown additive JSON fields, but cannot resolve new `scope:` input
  keys; those receipts report could-not-check rather than unchanged;
- a legacy record (no `wake_schema`) parses as an **incomplete** receipt and stays visibly
  unclassified — never a fabricated hold;
- the receipt is REQUIRED on every new `verify-fail` / `blocked` record (the writer refuses one
  without a complete receipt, naming the first missing field; see "Failure records" below) and on
  any record that claims `wake_schema: "verify-wake-v1"`;
- the additive keys never invalidate or shrink an existing record: records are IMMUTABLE (a
  correction is a NEW record — a fresh `ts`/digest — never an edit of an existing one), and the
  legacy log they replace stayed append-only for the same reason.

## Fields (`wake_schema: "verify-wake-v1"`)

| Field | Meaning |
|---|---|
| `receipt_id` | stable ID; a duplicate ID is the SAME event, never a second one |
| `repo`, `brief` | owner/repo (one slash, see "Join keys") and `<stream>/<NN>` the receipt is for |
| `verifier` | the TRUSTED-WRITER identity (the engine's RunnerID / signed verdict principal), never a free-text assertion |
| `outcome` | observed outcome (`verify-fail` / `blocked` / …) |
| `rows` | exact Verify-row identities held by this receipt (empty = the whole brief); positive integers retain their JSON number form, suffixed IDs use strings such as `"6a"`; `6` and `6a` never alias |
| `inputs` | declared input scope: `input-key -> revision`. For a brief file's own `file:<path>` key this is the revision AS IT LANDS — the copy on the target branch at write time, which already carries this landing's own Evidence append (the writer reads it from the forge and refuses a mismatch; #882 Task step 3(c)) — never the pre-Evidence copy hashed at wake-evaluation time. For every other declared deliverable, the revision observed at receipt time |
| `tool_version` | applicable tool version at receipt time |
| `blocker_kind` | one of the closed set below |
| `blocker_ref` | issue/PR/action the blocker points at |
| `wake_predicate` | the checkable wake condition, one of the closed set below |
| `deadline` | RFC3339/date, for `declared-deadline-reached` |
| `recheck_reason` | required for `explicit-recheck-with-reason`, which `deskevidence` also refuses without `repo` and `verifier` |
| `prs` | the merged changes that delivered the brief: a list of `{repo, number, merge_sha}`, or — on a landed record, written by the writer only — `{withheld}` for a change the register's audience may not see. **Verifier-asserted, writer-dereferenced** (see "Join keys") |
| `prs_unknown_reason` | closed set (`no-pr-delivery`); required exactly when `prs` is an explicit empty list, and valid only then |
| `verifier_tier` | `any` or `strong` — the tier the run was admitted at; never a vendor or model name. Must equal the admitted binding's tier when it carries one |
| `started`, `finished` | RFC3339 UTC; `started <= finished <= ts` |
| `rows_passed`, `rows_total` | how many Verify rows passed, out of how many the brief has |
| `row_results` | optional in the wire schema; [new producers](../../verify-outcome-rows.md#producer-migration-covered-rows-are-not-held-rows) require it whenever `rows` is non-empty. List of `{row, result}` (`pass` / `fail` / `could-not-run` / `deferred`) covering ALL `rows_total` rows; its length equals `rows_total` and its `pass` count equals `rows_passed` |
| `attempts` | optional, 1-16 entries: every run of the Verify table in the dispatch, full or partial, in order. Each entry has exactly `attempt` (numbered 1..n contiguously), `disposition` (`credited` / `uncredited` / `discarded`), `reason` (absent for `credited`; `uncredited` takes `local-build`, `not-credited` or `credit-unchecked`; `discarded` takes `env-fault` or `superseded`), optional `cause_ref` (the `blocker_ref` grammar; required for `env-fault`), `started` <= `finished` (RFC3339 UTC) and `rows_run` (1..`rows_total`). Windows ascend without overlap inside the record's own `started`/`finished`, which the record must carry, with `rows_total`. At most one `credited` entry, and it is the last one; a `verified` record with `attempts` ends in `credited`. Unknown or case-variant keys are refused, naming the attempt and the rule. A discarded run keeps its entry. Read by `deskperf reruns`; never changes what is credited |
| `dispatch_ref` | optional `<claim_key>@<YYYYMMDDTHHMMSSZ>.<12 lowercase hex>` (prefix 1-226 printable ASCII bytes, no `@`). **Self-reported and stays so** — the writer checks the shape, never that the dispatch happened |
| `dispatch_ref_sha256` | written by the writer only, on a private register, in place of `dispatch_ref`; never valid input |

Input revisions cover the **Verify definition**, the **relevant deliverable/dependency
revisions**, and the **applicable tool version**. Keys are opaque to the evaluator; the
already-authorized reader interprets them. The offline reader understands `tool`,
`file:<repo-relative-path>`, `file:<directory>/` (one content digest over every file a
declared directory holds, written in place of per-member `file:` keys), and
`scope:<canonical-declaration>[/]`; the trailing `/`
is written exactly when the declaration is a literal observed as a directory, and
readers accept a directory key in either form (see the
[declaration contract](../../declared-input-scope.md)). Each scope digest
records the admitted declaration's path kinds and sorted membership, including a
literal planned path's absence. Directory/glob member additions or removals and
planned-file creation can therefore wake work without a pre-existing content key.
File keys still hash the original admitted observation Source; the brief's key
still hashes landed Evidence, and the supplied tool-version contract is retained.

The [declaration contract](../../declared-input-scope.md) is shared by derivation,
all-file coverage, Source-to-Evidence shape checks and the root reader. A new
declaration, kind or membership between Source and Evidence requires fresh admission
and observation. No target-branch repair replaces the original observed bytes.
Historical receipts stay immutable. If today's declarations need scope keys a
historical receipt lacks, the root reader reports could-not-check and requires a
fresh admission/observation; it cannot assert an unchanged hold. An independently
observed input change still fires even when another scope could not be checked.
Older readers encountering the new scope keys report could-not-check on unknown
keys, and a reader older than the slash form reports could-not-check on a
`scope:<decl>/` key, never unchanged. Custom readers must opt into the optional scope-completeness interface to
provide this authoring-aware check; opaque reader semantics otherwise stay intact.

**A tool-only change holds (2026-11-04, #2310).** The `tool` key stays a recorded input: the
receipt says truthfully which tool version ran. But when the tool version is the **only**
declared input whose revision differs, the receipt **holds**, with a reason naming the change
(`tool-only change (<was> -> <now>); blocker unmoved`), and the planner goes on to read the
blocker as for an unchanged receipt. A tool release by itself does not move a blocker: across
four releases every tool-only wake re-surfaced an unmoved blocker and no re-run changed a
verdict, so the wake cost one fleet-wide re-dispatch per release and nothing else. A tool
change together with any other changed input still fires, and the changed list names every
key, `tool` included. An unreadable input still makes the read could-not-check. A verifier who
believes a release fixed the blocker uses `explicit-recheck-with-reason`, or a
`referenced-action-completed` blocker that names the fixing change. Nobody re-declares a
receipt's tool version to force a hold. Verify rows that passed under the earlier tool
version are carried forward as passed after a tool-only change; they are not re-run under the
new tool. The test is on the input **key**: a declared file whose path is `tool` (key
`file:tool`) is a file input, and its change wakes.

### Blocker kinds (closed set) → next actor

`implementation` → worker · `check-definition` → brief-author · `human-action` → human ·
`environment` → operator · `unknown` → verifier (reclassify). A value outside the set makes the
receipt incomplete.

### Wake predicates (closed set)

- `relevant-input-changed` — a declared input's current revision differs from the recorded one.
- `referenced-action-completed` — the referenced external action has completed.
- `declared-deadline-reached` — a declared calendar deadline is at/after now.
- `explicit-recheck-with-reason` — an operator asked for a recheck, with a stated reason.

## Join keys

A new `verify-wake-v1` record also carries the keys that join an outcome to what delivered it and
to the run that produced it: `prs` (or an explicit `prs: []` with `prs_unknown_reason`),
`verifier_tier`, `started` and `finished`. The other join keys are optional. A legacy-shape
`verified` record needs none of them — but any it does carry are checked exactly as below.

- **`prs` and `dispatch_ref` are verifier-asserted.** The writer dereferences each `prs` entry
  against the forge before landing — the change exists, is merged, its merge commit equals
  `merge_sha`, and that commit is in the record's history — and refuses (exit 5) the first entry
  that fails one of those checks, each with its own refusal. A forge read that cannot be made
  (error, a merged change with no merge commit reported, an unparseable change URL, a token that
  cannot read the repository) is could-not-check (exit 6), never a pass. GitHub answers 404 for a
  private repository the token cannot read, so a not-found answer for an entry whose repository is
  not the register is could-not-check (exit 6), not "does not exist"; only a not-found answer in the
  register's own repository is the exit-5 refusal. `dispatch_ref` is only
  shape-checked.
- **A repository is `owner/name`.** It has exactly one slash, and each part is 1 to 100 of the
  characters `A-Z a-z 0-9 . _ -` and is neither `.` nor `..`. This holds for `repo` in every `prs`
  entry. The register that a record lands in must have exactly one slash too. A GitLab project in
  nested groups (`group/subgroup/project`) has more, so the writer refuses it with exit 5 before it
  reads anything from the forge. Nested groups are not supported here.
- **"Ancestry" by forge.** On GitHub, a change in the register's own repository must have its merge
  commit as an ancestor of the record's `sha`; a change in another repository, an ancestor of that
  repository's default-branch tip. GitLab has no compare read here, so the writer instead requires
  the change to have merged into the repository's default branch no later than the record's `ts`.
  That fallback is WEAKER: it does not show the record's `sha` contains the merge commit.
- **Key uniqueness.** A record in which any JSON object repeats a key, or carries two keys that
  differ only in letter case (`brief` / `Brief`), is refused naming the key — the record would
  otherwise resolve to one value in the writer's check and another in the next reader. Keys are
  spelled exactly as in the table.
- **Failure records.** A `verify-fail` or `blocked` record must carry a COMPLETE receipt: the
  writer names the first missing field, in the order `wake_schema`, `receipt_id`, `blocker_kind`,
  `wake_predicate`, then the predicate's own input (`inputs`, `blocker_ref`, `deadline` or
  `recheck_reason`). "Complete" means the receipt is well-formed in this sense and, on a
  `verify-wake-v1` record, that the join keys above are present.
- **Redaction.** The writer rewrites every record for the register it lands in, from the register's
  LIVE visibility read at write time (an allow-list: any unrecognised or unreadable value is
  treated as non-private, and a read error is exit 6):
  - a **private** register keeps `prs` in clear (repository names spelled as the forge spells
    them) and replaces `dispatch_ref` with `dispatch_ref_sha256`, the sha256 of the full ref;
  - any other register keeps a `prs` entry in clear only when its own repository is exactly
    `public`; every other entry becomes `{withheld: sha256("<repo>#<number>@<merge_sha>")}`, and
    `dispatch_ref` is dropped and not hashed.

  Then the writer goes through **every other value** of the record, at any depth and under any key
  (`blocker_ref` and `recheck_reason`, for example). In a register that is not private, a reference
  to another repository stays only when that repository is exactly `public`; otherwise `withheld`
  stands in its place. A reference is one of these:
  - a value that is `owner/name` and nothing else, except a brief such as `example-stream/14` and a
    `model` named `vendor/model`;
  - `owner/name#1`, `owner/name!1` or `owner/name@<commit>` anywhere in a text;
  - a page of a forge. The host is a forge when its name contains `github` or `gitlab`, or when it is
    the host of the roster's GitLab instance (`GITLAB_API_BASE`), whatever that is called. On any
    other host a page counts when its path has the form of a forge page, such as
    `owner/name/issues/1` or `group/project/-/`;
  - a bare `owner/name` inside a text, also as the start of a longer path, after the name of a forge
    host, after a port (`host:2222/owner/name`, whatever the host), or in the address of any other page, when the roster names the owner. The owner of the
    register counts as named. The roster names owners in `ASSAY_ALLOWED_REPOS` (`owner/*`
    included), `ASSAY_SCAN_REPOS`, `ASSAY_HOME_REPO`, `ASSAY_RELEASE_REPO` and `ASSAY_REPO_FORGES`.
    With any other owner it stays, because text such as `and/or` has the same form. A file path that
    starts with a directory named like such an owner is taken for a repository.

  **Names of members (the keys) stay as they are**, with one exception: a `repo-source:<repo>` key of
  `inputs` becomes `repo-source:withheld`. The outbound content scan is what covers a private name in
  any other key, and a private name in a text that has none of the forms above.

  Redaction runs before the outbound content scan, so a private repository that has one of these
  forms is rewritten, not refused. A private register keeps every `prs` entry and every other
  reference in clear, on the assumption that the register's audience may see every repository the
  verifier delivered to.
  A rewritten record is re-encoded compactly with its object keys in sorted order and without HTML
  escaping of `<`, `>` and `&`, so its bytes may differ from the submitted ones in key order and whitespace; a record
  with nothing to rewrite lands byte for byte. Caveat: the register's visibility is read at write time only. A private
  register later made public carries its earlier records in its git history, with the clear `prs`
  and the `dispatch_ref_sha256` digest.
- **Target tie.** Redaction must not move a record: the brief and `ts` of the written record equal
  the submitted ones byte for byte, and the final path is still the one the verifier's attestation
  admitted. Otherwise the landing is refused (exit 5) and nothing is written.

## Evaluation — the four states

The evaluator (`deskkit.WakeReceipt.EvaluateWake`) is pure: all external observation arrives
through an **already-authorized reader** (`deskkit.WakeInputs`) and the clock is injected. This
work adds **no production probes** — the offline reader answers revision queries from the local
tree (content hashes + the tool version) and NEVER observes an external action (that stays
could-not-check until an authorized online reader supplies it).

| State | When | Scheduling effect |
|---|---|---|
| **hold** | a complete receipt whose wake condition is not met | a VISIBLE `wait` row naming the blocker + next actor; excluded from costly dispatch |
| **fire** | the wake condition was met (input/Verify-def changed, possibly with the tool too, unless `docs/verify-wake.md` holds a source-only change behind its blocker; action completed, deadline reached, explicit recheck) | dispatch the affected work |
| **could-not-check** | a declared input could not be read | surfaced as could-not-check — never rounded up to unchanged, never an empty queue or a pass |
| **unclassified** | a legacy or incomplete receipt (missing schema/id, unknown vocabulary, or an empty input scope for `relevant-input-changed`) | eligible for exactly one ordinary classification pass; never a fabricated hold |

Invariants the tests pin (`tools/desk/cmd/verifyloop/wake_test.go`, `tools/desk/internal/deskkit/verifywake_test.go`):

- An unchanged receipt stays a WAIT across a process restart (the receipt lives in the record;
  the classifier is stateless).
- An **unrelated** commit does not wake work when the declared inputs are known unchanged; an
  **incomplete input scope cannot establish unchangedness**, so it refuses to claim a hold.
- A **partial** hold dispatches only non-held rows whose PASS is not already
  observed on the unchanged receipt. A complete `row_results` inventory must name
  every current Verify identity exactly once, match `rows_total`/`rows_passed`,
  and never claim a held row also passed. Missing, foreign, duplicate or
  contradictory coverage is visibly **could-not-check**, never a manufactured
  hold. Prior observations are neither new Evidence nor a whole-brief PASS.
  Two unchanged selections, including after a restart, remain WAIT when every
  non-held row already passed. Changed inputs, a closed blocker and a reasoned
  explicit recheck still wake the work through the existing first-match rules.
- Old count-only receipts can establish this completion only for the original
  contiguous numeric inventory, exact total and `rows_passed == non-held rows`.
  Counts never assign PASS to individual rows. Suffixed or non-contiguous
  inventories require exact `row_results`; they are not rounded to numeric rows.
  The numeric constructor remains source-compatible, and the scheduling reader
  and writer preserve numeric and suffixed IDs through append-only receipts.
  Older binaries that cannot decode suffixed IDs need the upgraded reader; no
  compatibility downgrade may strip suffixes. This scheduling addition does not
  change the separate integer-only signed `verdict-v1` execution schema.
  Its historical `Atoi` numeric execution lexemes remain supported separately.
  Every nonempty noncanonical cell in the scheduling inventory is retained and makes
  partial reuse could-not-check; it is never omitted to manufacture full coverage.
  A malformed latest wake-v1 receipt stays visibly could-not-check for its brief;
  it cannot disappear into an unclassified run or an older hold. The writer also
  refuses noncanonical casing of row-list keys, exact held/PASS overlap, and counts
  exceeding the non-held inventory. When an inventory is reported, held IDs must
  appear in the exact `row_results`, or lie within the count-only numeric range
  `1..rows_total`. Legacy receipts without either inventory remain readable.
  An earlier source or clock uncertainty retains
  its original reason. Rows deferred by the current offline envelope stay explicitly
  unrun and are excluded from newly runnable identities; exclusion never marks them PASS.

- A duplicate `receipt_id` (the latest record per brief wins — the newest `ts`, never file or
  line position) does not create another event.

## Migration

- **No backfill.** Records landed before the join keys existed are not rewritten; a reader treats
  every join key as absent on them.
- **Legacy rows** (pre-v1) stay valid and are read exactly as before; they classify as
  `unclassified` (one pass), which reproduces today's behaviour — the first complete receipt a
  run produces begins the wake scheduling.
- **Rollback** is the previous released binary/skill pin. Older readers ignore unknown
  additive JSON fields, but receipts containing `scope:` input keys report could-not-check
  because the older reader cannot resolve those keys; the same holds for a directory key
  in the `scope:<decl>/` form read by a reader older than that form, and for a `file:<dir>/`
  directory content key read by a reader older than that key. Receipts are never erased or
  relabelled to make a rollback look clean.
- **Directory content keys** (`file:<dir>/`) are additive within `verify-wake-v1`: no schema
  bump. Records holding per-member `file:` keys for a directory stay valid and are read as
  before; new records write one `file:<dir>/` key per declared directory instead (see the
  [declaration contract](../../declared-input-scope.md#directory-content-keys)). A pending,
  not-yet-landed record derived before the change no longer matches the writer's
  re-derivation, so its item is could-not-check and is not dispatched (neither held nor
  re-verified) until the pending Evidence lands or its record is re-issued.
- **Explicit recheck** is the operator's escape hatch: an `explicit-recheck-with-reason` receipt
  wakes the work regardless of the other predicates, with the reason recorded.
