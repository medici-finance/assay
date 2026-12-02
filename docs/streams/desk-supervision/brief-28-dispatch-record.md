---
brief: assay:assay:desk-supervision:28
title: Dispatch record — one line per dispatch joining brief, PR, session and model tier
why: >-
  When the desk launches an agent onto a brief or a pull request, nothing durable says which brief,
  which pull request, which session and which model tier that launch was. The only trace is a label
  on the pull request (and only once one exists) plus a free-text audit line, so no later analysis
  can ask "how often does a strong-tier worker need a second dispatch?" or connect a verify failure
  back to the dispatch that produced the work. This brief writes one structured line per dispatch,
  locally beside the audit log, and defines `dispatch_ref` — the one key every other pipeline record
  uses to point at a dispatch.
wave: 0
depends: []
unblocks: ["desk-supervision/29", "desk-supervision/30", "desk-supervision/34", "desk-supervision/35"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 2
authored: 2026-10-06 by an ad-hoc authoring session for the driver (pipeline analysis records)
exec-tier: strong
exec-tier-why: >-
  (a) the dispatch_ref shape and the release-side pairing are design choices the facts constrain but
  do not fully pre-specify; (b) the key is minted in deskdispatch, persisted in worktree config, read
  back by deskclaim-ref at release and consumed by sibling records, so correctness is cross-component.
domain: complicated
outcome: none
sources:
  - "research note (driver-held, 2026-10-06): an independent review of applying decision models and statistical learning to the pipeline found the records cannot be joined; the only key surviving every stage is brief → PR → head SHA → dispatch claim/session → verify receipt"
  - "sibling verify-outcome join-keys brief (brief 27, merged in #2287) — adds an OPTIONAL `dispatch_ref` to verify-outcome records and defers its definition to a dispatch-side brief; this is that brief"
  - "code read 2026-10-06 @ 1fbf1153f: the claim key is per ITEM, not per dispatch (claimKeyFor, tools/desk/cmd/deskdispatch/dispatch.go:1800-1834); a re-review re-acquires the SAME key (plugins/assay/skills/pr-review-desk/SKILL.md:345-348), so the bare claim id cannot identify one dispatch"
  - "freshness-checked 2026-10-06 @ 1fbf1153f (origin/main): no dispatch record exists; deskdispatch's only durable outputs are the forge claim ref, the `assay.runKey` worktree config (dispatch.go:464-478), the `dispatched-model:`/`dispatched-tier:` labels when --pr is known (dispatch.go:1494-1512; deskkit/modelstamp.go:106,110), and one audit line whose repo/pr/headSHA fields deskdispatch leaves empty (dispatch.go:1944-1967)"
consumers:
  - "tools/desk/cmd/deskdispatch/dispatch.go (mints dispatch_ref after claim-acquire, records assay.dispatchRef at worktree-create, writes the record at model-stamp): fixed-here (helpers in cmd/deskdispatch/dispatchrecord.go)"
  - "tools/desk/cmd/deskdispatch/brief.go (reads the brief's own `brief:`, `exec-tier:` and `effort:` frontmatter): fixed-here"
  - "tools/desk/internal/deskkit/dispatchrecord.go (the record type, validator and append writer): fixed-here"
  - "tools/desk/cmd/deskclaim-ref/claim.go (cmdRelease writes the `released` line): fixed-here"
  - "tools/desk/README.md (new `The dispatch record` section, covering deskdispatch and deskclaim-ref): fixed-here"
  - "worker usage counts at claim release (joins on dispatch_ref): follow-up desk-supervision/34"
  - "records-and-retention page (lists this record's location, writer, schema and retention): follow-up desk-supervision/35"
  - "verify-outcome records' optional dispatch_ref (sibling brief 27, merged in #2287): out-of-scope (that brief landed separately and reads this definition; its verifier reads `assay.dispatchRef` from its own dispatched worktree, which this brief writes)"
  - "tools/desk/internal/deskkit/killswitch.go (per-run stop reads assay.runKey): out-of-scope (assay.runKey is left byte-identical; the new assay.dispatchRef is a separate key — Verify row 7 proves the neighbour is untouched)"
  - "tools/dispatch-claim.sh (the legacy bash claim tool): out-of-scope (fallback for trees without the Go binary; it writes no released line, which this brief documents as a known gap rather than porting record-writing into shell)"
---

# Brief 28 — Dispatch record — one line per dispatch joining brief, PR, session and model tier

## Context
files:
- **add** `tools/desk/internal/deskkit/dispatchrecord.go` (planned) + `tools/desk/internal/deskkit/dispatchrecord_test.go` (planned) — `DispatchRecord` type, `ValidateDispatchRecord`, `AppendDispatchRecord`, `MintDispatchRef`.
- **edit** `tools/desk/cmd/deskdispatch/dispatch.go` — mint the ref after step 1, record it at step 2, write the record at step 5.
- **edit** `tools/desk/cmd/deskdispatch/brief.go` — read `brief:`, `exec-tier:`, `effort:` with the existing regex extractor.
- **add** `tools/desk/cmd/deskdispatch/dispatchrecord_test.go` (planned).
- **edit** `tools/desk/cmd/deskclaim-ref/claim.go`, `tools/desk/cmd/deskclaim-ref/releaserecord_test.go` — the `released` line, and the test that pins it.
- **edit** `tools/desk/README.md` — deskdispatch and deskclaim-ref sections.
- **add** `changelog/desk-supervision-28.md` (planned).

facts (all read 2026-10-06 @ 1fbf1153f):
- **The claim id is per item, not per dispatch.** `claimKeyFor(item, repo)`
  (`tools/desk/cmd/deskdispatch/dispatch.go:1829-1834`): a key already containing `--` passes
  through; otherwise `deskkit.RepoShortLabel(repo) + "--" + item with "/" → "--"`, e.g.
  `assay--desk-supervision--28`. The claim lands at `refs/dispatch/<key>`
  (`deskclaim-ref/claim.go:32`; `deskkit/claimref.go:71` `DispatchClaimActiveRefsPrefix`) under the
  default forge-ref store; `deskkit.ResolveClaimStore` (`deskkit/claimstore.go:208`) may choose
  another store, but the key is the same in every store.
- **The same key recurs.** A released claim is re-acquired under the same key on re-dispatch; a
  stale claim is reclaimed under the same key (`cmdAcquire` → `cmdSteal`, `claim.go:217-221`); and a
  re-review runs "the SAME original-key ceremony … never change the key"
  (`plugins/assay/skills/pr-review-desk/SKILL.md:345-348`). There is no `--rr`/attempt flag in
  deskdispatch (`dispatch.go:149-171`, the full flag set). The claim tag's date is not stable either:
  `progress` rewrites the tag (`claim.go:244`).
- **Exclusivity does NOT make (key, acquire time) unique.** While a claim is held, a second
  acquire is refused (exit 5), so at most one live dispatch exists per key at any INSTANT. That
  says nothing about two runs one after the other: a release followed by a re-acquire inside the
  same wall-clock second (deskdispatch's own abort-then-retry path, a fast stale reclaim) yields the
  same key at the same one-second timestamp. A timestamp alone therefore cannot make a per-run id;
  the definition below adds a random component.
- deskdispatch already records `assay.runKey = <claim key>` in the agent worktree's
  `git config --worktree` (`dispatch.go:464-478`); `deskkit/killswitch.go:38-39` reads it for the
  per-run stop. Item keys match `itemKeyRe` `^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`
  (`dispatch.go:100`), so a claim key never contains `@`.
- Step order is pinned: claim-acquire, worktree-create, roster-register, decision-gate, model-stamp,
  queue-label, prompt-emit (`dispatch.go:60-68`). `stepStamp` returns `SKIPPED` (no `--model`),
  `PENDING` (no `--pr`) or applies `dispatched-model:<slug>` + `dispatched-tier:<tier>`
  (`dispatch.go:1494-1512`; prefixes `deskkit/modelstamp.go:106,110`).
- Audit: `deskkit.Entry` (`deskkit/audit.go:66-87`) has `repo`, `pr`, `headSHA`, `sessionTag` but no
  brief; deskdispatch's `audit()` (`dispatch.go:1944-1967`) sets only tool/verb/result/detail/title.
  It is written to `<StateDir>/audit.jsonl` (`audit.go:340`), StateDir = `~/.config/assay`
  (`deskkit/killswitch.go:65-80`), mode 0600. `deskkit.SessionTag()` (`audit.go:270-281`) is the
  session tag source. Per-step timing exists only under `DESK_TRACE=1` (`deskdispatch/main.go:211`).
- `deskclaim-ref release <id>` (`claim.go:261-275`) deletes the claim and logs `released <id>`
  (or `(no claim — no-op)`); deskdispatch's abort path calls the same tool with cwd = `--root`
  (`releaseClaim`, `dispatch.go:1120-1121`).
- single-point-of-failure: the dispatch_ref minted once in deskdispatch — backed by the record
  validator (refuses a ref whose prefix is not the record's own `claim_key`, or whose suffix is not
  the timestamp-plus-random shape). Uniqueness rests on the random component, not on the claim
  ref: exclusivity only rules out two LIVE claims at one instant. A collision needs the same key,
  the same second and the same 48 random bits.

### `dispatch_ref` — the definition (authoritative for desk-supervision/29–35)
`dispatch_ref = <claim_key> "@" <acquired_at> "." <nonce>`, where `claim_key` is exactly
`claimKeyFor(item, repo)` (the `<id>` of `refs/dispatch/<id>`), `acquired_at` is the UTC time
deskdispatch read immediately after claim-acquire returned 0, in ISO-8601 basic form
`YYYYMMDDTHHMMSSZ`, and `nonce` is 12 lowercase hex characters (48 bits) drawn from a
cryptographically secure source (`crypto/rand`) at mint time. Full grammar:
`^<claim_key>@[0-9]{8}T[0-9]{6}Z\.[0-9a-f]{12}$` for the record's own `claim_key`. Example:
`assay--desk-supervision--28@20261006T141502Z.3fa9c01b7d2e`. The claim id alone is NOT the key: it
names the item, and every re-dispatch, re-review and stale reclaim reuses it. The timestamp alone
is NOT enough either: one-second resolution lets two runs of the same item share it, which is why
the nonce is part of the definition. If the secure source fails, the mint returns an error, the
dispatch proceeds with `dispatch_ref` null and the WARNING of Task 3 — it never falls back to a
weaker source and never invents a ref.

**Visibility rule.** `dispatch_ref` embeds the claim key (a repo label and an item key), so it is
local state: it is written in clear only to the desk's local state directory and the agent
worktree's config, and NEVER in clear to any non-private surface — a forge comment, label or
review body, a public register, or a file committed to git. A consumer that must express the join
on such a surface writes at most a sha256 digest of the FULL ref (every consumer in
desk-supervision/29–35 and the sibling verify-outcome brief must follow this). The 48-bit nonce is
what makes that digest not recoverable by enumerating claim keys and timestamps; the digest is
still a stable identifier, not a secret, and a consumer must not rely on it for confidentiality of
anything beyond the claim key. A record that must point at all
dispatches of one item uses `claim_key` (the part before `@`). A record that cannot know
`dispatch_ref` joins by PR (`repo` + `pr` number + head SHA), or by `repo` + `branch` = the PR's head
branch for a fresh worker dispatch whose PR did not yet exist.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Record type (deskkit).** Add `DispatchRecord` with JSON keys: `schema` (const
   `dispatch-record-v1`), `event` (`dispatched` | `released`), `ts` (RFC3339), `dispatch_ref`
   (string or null), `claim_key`, `repo` (owner/name), `item` (the item key as given), `brief`
   (the brief's frontmatter `brief:` id, or null), `kit` (worker/review/verifier…), `branch`
   (null for a detached review/verifier dispatch), `pr` (int or null), `session_tag`
   (`deskkit.SessionTag()`), `tier` (`--tier`: `any`|`strong`), `brief_exec_tier` and
   `brief_effort` (frontmatter values or null), `model_stamp` (`applied`|`pending`|`skipped`),
   `attempt_local` (int — 1 + count of earlier `dispatched` lines with the same `claim_key` in THIS
   store; a local ordinal, documented as such). `MintDispatchRef(claimKey, t, rnd io.Reader)` builds the ref from an injected clock value and an
   injected entropy source (production passes `time.Now().UTC()` and `crypto/rand.Reader`), so a test
   can fix both.
   `ValidateDispatchRecord` refuses: unknown schema/event; `tier` or `brief_exec_tier` outside
   `any`/`strong` (so a vendor model name can never be a tier value); a `dispatch_ref` that does not
   parse as `<claim_key>@YYYYMMDDTHHMMSSZ.<12 lowercase hex>` for the record's OWN `claim_key`; `brief_effort` outside
   `S`/`M`/`L`; a `kit` outside the kit vocabulary; a `repo`, `item`, `brief`, `branch` or
   `session_tag` outside its identifier grammar (for `repo`, every forge-name slug up to 256 bytes
   in all, since the dispatcher admits a repo by roster membership alone, and a longer rostered
   repo loses its line with a WARNING because `repo` is not nullable; for `item` and `branch`, the
   dispatcher's own rules within the 256-byte cap; `<stream>/<NN>` or
   `<cell>:<alias>:<stream>:<NN>` for `brief`; one token for `session_tag`); any string field over
   256 bytes or containing a control
   character. There is no free-text field, because the validator refuses one, and no model slug:
   the record carries tier only (the model slug stays on the PR's existing stamp label, joinable
   via `pr`). The writer drops what it cannot record rather than lose the line: an out-of-grammar
   `brief`, `brief_exec_tier` or `brief_effort` value and a branch over 256 bytes are recorded
   null, and an out-of-grammar session as `unknown`.
2. **Writer.** `AppendDispatchRecord` validates, then appends one line to
   `<StateDir>/dispatch-records.jsonl` (mode 0600, O_APPEND), beside `audit.jsonl`. Never committed
   to git. No rotation in this brief (low volume: one line per dispatch).
3. **deskdispatch.** Immediately after `stepClaim` returns nil (`dispatch.go:339`), mint
   `dispatch_ref` from `plan.claimKey`, the current UTC time and a fresh nonce. The clock and the
   entropy reader are fields on the dispatch plan so a test can inject them. At worktree-create, next to
   `assay.runKey`, record `git config --worktree assay.dispatchRef <dispatch_ref>`; a failure there
   is a WARNING, same as the runKey one. After the model-stamp step returns (step 5), write one
   `dispatched` record (`model_stamp` from the step's outcome). A record-write failure prints
   `deskdispatch: WARNING: could not write dispatch record: …` and NEVER fails a dispatch whose
   claim and worktree stand. `--dry-run` writes no record and mints no ref. Also add
   `dispatch_ref=<ref>` to the audit `detail` of a prepared dispatch (the audit log is local state,
   mode 0600, so the visibility rule allows it).
4. **Brief frontmatter.** In `brief.go`, read `brief:`, `exec-tier:` and `effort:` with the same
   extractor as `gate:`; unreadable or absent → null, never a guess.
5. **Release line (deskclaim-ref).** In `cmdRelease`, after a delete that removed an EXISTING
   claim, append a `released` record: `claim_key` = the id, `dispatch_ref` = the cwd worktree's
   `assay.dispatchRef` IF its prefix before `@` equals the id, else null; `repo` from `--repo`; all
   dispatch-only fields null. A no-op release writes nothing. A write failure warns on stderr and
   never changes the release's exit code. A `released` line with null `dispatch_ref` pairs with the
   latest earlier `dispatched` line for the same `claim_key` (exclusivity makes that unique);
   document this rule.
6. **Docs + changelog.** `tools/desk/README.md`: the record path, the `dispatch_ref` definition
   (copy the Context subsection), the pairing rule, the legacy bash claim tool gap, and what is never
   recorded (task 1's exclusions). Changelog fragment with highlight bullets.

Never recorded (state in the README too): prompt text, brief body, PR/issue text, tool output,
transcripts, vendor model names, any per-person metric. These records are for aggregate analysis
per brief / tier / kit, never for ranking people or agents.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | exit 0 | check:ci |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | exit 0; subtests each refused: tier `opus-4.8`; brief_exec_tier `fast`; dispatch_ref `other--x--1@20261006T141502Z.3fa9c01b7d2e` on a record whose claim_key is `assay--x--1`; dispatch_ref without `@`; dispatch_ref with no nonce (`assay--x--1@20261006T141502Z`); a nonce of the wrong length, with uppercase hex or with a non-hex character; effort `XL`; a field holding a newline; unknown event; prose, a link, markup, U+202E, U+200B or U+2028 in `brief`; prose in `item`, `branch`, `repo` and `session_tag`; a `kit` outside the vocabulary. A valid `dispatched` and a valid `released` record are accepted, and so is each identifier shape the dispatcher writes | check:ci +mutation |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | exit 0; a stubbed real dispatch with `--brief` writes exactly ONE `dispatched` line whose `claim_key` equals the key passed to the stubbed `acquire`, whose `dispatch_ref` starts with that key + `@`, and whose `brief`/`brief_exec_tier`/`brief_effort` match the fixture brief's frontmatter; a `--dry-run` writes zero lines | check:ci |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | exit 0; the worktree's `assay.dispatchRef` equals the record's `dispatch_ref`, and two sequential dispatches of the same item (release between) produce two DIFFERENT refs with the same `claim_key` and `attempt_local` 1 then 2 — run with the injected clock FIXED to one instant for both dispatches (the same-second case) and a seeded entropy reader that yields different bytes each call, so the result never depends on wall-clock timing; a second subtest with a failing entropy reader leaves `dispatch_ref` null, prints the WARNING and still exits 0 | check:ci +flow |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | exit 0; subtests: release of a held claim from a worktree carrying a matching `assay.dispatchRef` writes a `released` line with that same ref; a non-matching `assay.dispatchRef` yields `dispatch_ref: null`; a no-op release writes nothing; an unwritable record store leaves the release exit code 0 | check:ci +flow |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | exit 0; with the record store unwritable the dispatch exits 0, prints the WARNING line, and the claim is NOT released | check:ci +mutation |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | exit 0 (the existing `assay.runKey` behaviour the per-run stop reads is unchanged) | check:ci +neighbour |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | exit 0 (every `consumers:` routing above is corroborated by the implementation diff) | check:ci |
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` (run right after one real dispatch, while its agent still holds the claim) | exit 0; jq prints `true`; `deskclaim-ref show` prints `HELD` followed by that same key — the recorded `claim_key` is the live claim on the forge, not a re-derivation | gate:model +dereference |

Pre-mortem → detection map:

| Failure mode | Caught by |
|---|---|
| `dispatch_ref` defined as the bare claim id, so a re-review collides with the first review | row 4 (two dispatches, two refs) |
| Two runs of one item inside the same second share a ref, silently merging them in every join | row 4 (clock fixed to one instant, refs still differ), row 2 (a ref with no nonce is refused) |
| The ref is written in clear to a forge comment, a public register or a committed file | review-only on the consumers' diffs — the visibility rule is the definition; a mechanical check belongs to each consumer's own brief |
| Recorded `claim_key` is re-derived and drifts from the key actually acquired (e.g. alias config) | row 3 (equals the stubbed acquire's key) + row 9 (resolves against the live claim) |
| A vendor model name lands in `tier`, or free text slips into a field | row 2 |
| Record write failure breaks or aborts dispatches | row 6 |
| Release line never links back (worktree key not written, or read from the wrong cwd) | rows 4 and 5 |
| `assay.runKey` accidentally replaced, breaking the per-run stop | row 7 |
| `attempt_local` read as a global attempt count across machines | review-only — README wording; the field name says local |
| Legacy bash claim tool releases leave no `released` line | review-only — documented gap; the Go tool is the preferred path |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/...` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordsRunKey' "${TMPDIR:-/tmp}/b28-runkey.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
| 8 | `statusgen --consumers --root .` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
| 9 | `L=$(tail -n 1 "$HOME/.config/assay/dispatch-records.jsonl") && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=1 | sha256:dedb70ddf05e | 2026-10-11 | assay-verifier-app[bot] @ f68adb19ca4e (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#2624 run=524387fc0c1ac5137d86a7b7ff00ee49a231ee4907f8f81813fca9a78f07effe source=f68adb19ca4eecc307b04ebab90b437e39fd47a4 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=any

### Verifier pass — 2026-10-11, assay-verifier-app[bot] (verify-desk, non-implementer), merged main f68adb19c
Delivering change: 8164deac5 (the commit on main carrying the `Brief: desk-supervision/28` trailer; single-parent squash onto 40b45182b). Host: darwin, go1.27.1, git 2.56.0, statusgen and desk-tools v1.0.39. Admission: deskdispatch --check-verifier exit 0 before the first row and again before this write (binding above).
The witness table above records rows 1-8 (check:ci) as could-not-run: its network-off sandbox is `unshare --net`, which this darwin host lacks. Each of those rows was run by hand at f68adb19c: once as written, once as a diagnostic with GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 and -count=1, and rows 1-7 a third time under a macOS sandbox-exec profile denying outbound network except loopback (an external HTTPS probe under the same profile failed to connect). Test output files went to TMPDIR outside the home.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | Verify row 1 | exit 0 | exit 0; `ok` for deskdispatch (177.1s), deskclaim-ref (3.4s), deskkit (240.9s), deskkit/untrustcorpus. Isolated git config: exit 0, same four `ok`. Network denied: exit 0, same four `ok` | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 2 | Verify row 2 | exit 0; every listed refusal subtest refuses; valid records accepted | exit 0; grep prints `--- PASS: TestDispatchRecord_Refusals`; 66 PASS lines, 0 FAIL, including tier_is_a_model_name, brief_exec_tier_fast, ref_of_another_claim_key, ref_without_@, ref_with_no_nonce, nonce_too_short/too_long/uppercase_hex/non-hex_char, effort_XL, field_holds_a_newline, unknown_event, brief_is_prose/link/markup, brief_has_RLO/ZWSP/LSEP, item/branch/repo/session prose, kit_outside_set, valid_dispatched_accepted, valid_released_accepted. Isolated git config: exit 0, 66 PASS, 0 FAIL. Network denied: PASS | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 3 | Verify row 3 | exit 0; one dispatched line, claim_key equals acquired key, frontmatter fields match; dry run writes zero | exit 0; `--- PASS: TestDispatchRecordWrittenAtModelStamp`; subtests real_dispatch_writes_one_line and dry_run_writes_nothing PASS (8 PASS lines, 0 FAIL). Isolated git config: exit 0, 8 PASS. Network denied: PASS | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 4 | Verify row 4 | exit 0; worktree ref equals record ref; two same-second dispatches give two refs, attempt_local 1 then 2; failing entropy gives null ref + WARNING + exit 0 | exit 0; `--- PASS: TestDispatchRefRecordedInWorktree`; subtests two_dispatches_two_refs and failing_entropy_leaves_null PASS. Test body read: clock fixed to 2026-10-06T14:15:02Z for both dispatches, counting entropy reader. Isolated git config: exit 0, 3 PASS. Network denied: PASS | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 5 | Verify row 5 | exit 0; matching ref carried, non-matching null, no-op writes nothing, unwritable store keeps exit 0 | exit 0; `--- PASS: TestReleaseWritesReleasedRecord`; subtests matching_ref_is_carried, other_item's_ref_is_null, malformed_matching_ref_is_null, no-op_release_writes_nothing, unwritable_store_keeps_exit_0 PASS. Isolated git config: exit 0, 6 PASS. Network denied: PASS | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 6 | Verify row 6 | exit 0; unwritable store: dispatch exits 0, WARNING printed, claim kept | exit 0; `--- PASS: TestDispatchRecordFailureNeverFailsDispatch`. Isolated git config: exit 0, 1 PASS. Network denied: PASS | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 7 | Verify row 7 | exit 0 | exit 0; `--- PASS: TestDispatchRecordsRunKey`. Isolated git config: exit 0, 1 PASS. Network denied: PASS | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 8 | Verify row 8 | exit 0, every consumers routing corroborated | exit 0 as written, but vacuous on merged main: `consumers: no brief files in the diff against f68adb19c — nothing to corroborate`. Diagnostic with --base 40b45182b --brief desk-supervision/28: exit 0; `summary: 5 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing` (the 5 fixed-here entries CORROBORATED; the 2 follow-up and 3 out-of-scope entries UNCHECKED, their files absent from the diff, which matches each stated routing) | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 9 | Verify row 9 | exit 0; jq prints true; deskclaim-ref show prints HELD with the same key | could-not-check. As written: exit 1, `tail: ...dispatch-records.jsonl: No such file or directory` (witness row 9 agrees: fail exit=1). Cause: the installed desk-tools are v1.0.39 built from 08d194b1, which is not a descendant of 8164deac5, so no installed binary writes dispatch records yet; this verifier's own dispatch (by v1.0.39) left no line. A live-claim read of this dispatch (deskclaim-ref show assay--desk-supervision--28) prints `HELD assay--desk-supervision--28`, but no recorded claim_key exists to compare it to. The row needs a dispatch by a desk-tools release that contains 8164deac5 | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |

Mutation probes (rows 2, 4 and 6; run on a scratch copy of tools/desk and forgeread at f68adb19c, never in this home; unmutated baseline passed first): (M1) dispatch_ref nonce made optional in the suffix grammar: row 2 test FAILS at ref_with_no_nonce; (M2) tier check replaced by accept-anything: row 2 FAILS at tier_is_a_model_name and brief_exec_tier_fast; (M3) the record-write WARNING replaced by panic(err): row 6 test FAILS; (M4) nonce read into a discarded buffer, so every nonce is zero: row 4 FAILS at two_dispatches_two_refs. All four mutants killed; sources restored and diffed clean.

Risk-bearing value: frontmatter risk is present, all four answers no, irreversible: no; but the trigger fires on path, because statusgen --lint NOTICEs (risk-files-crossread) that the brief declares tools/desk/internal/deskkit/dispatchrecord.go, which matches the security-path trigger tools/desk/internal/deskkit/ for medici-finance/assay. Enumerated over the delivering diff's deskkit record code:
- RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex, exactly the brief's definition; a collision needs the same claim key, the same UTC second and the same 48 random bits, and at most a few dispatches share one key-second, so the collision chance is about n^2/2^49, which is negligible. The 48 bits also make a sha256 digest of the full ref infeasible to recover by enumerating keys and seconds, which is the visibility rule's reason for the nonce.
- RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 "@" + 16 timestamp chars + 1 "." + 12 nonce chars), so any ref minted from an accepted key fits the 256-byte cap of dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74 (the brief's per-field cap). The range excludes 0x40 "@" and space, which keeps the key/suffix split unambiguous.
- RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:370 — the same mode the audit log uses (deskkit audit.go:341); the ref is local state under the visibility rule, so owner-only is the right mode.
- Ranked last, not derived (reversible operational knobs): scanner max line 1024*1024 @ tools/desk/internal/deskkit/dispatchrecord.go:396; dispatchRefTimeLayout = "20060102T150405Z" @ tools/desk/internal/deskkit/dispatchrecord.go:80 is the brief's literal ISO-8601 basic form, not a tunable.

**VERIFY: BLOCKED** — rows 1-8 meet Expect by hand at f68adb19c (row 8 only in its --base form; as written it is vacuous on merged main); row 9 (gate:model +dereference) is could-not-check because no installed desk-tools release contains 8164deac5 yet, so no dispatch record exists to dereference. Status stays implemented; re-run row 9 after a release containing 8164deac5 is installed and one real dispatch is made.

### Verifier re-run — 2026-10-15, assay-verifier-app[bot] (non-implementer), merged main 8efe5579d
Window: 2026-10-15T03:52:21Z to 2026-10-15T04:02:30Z (rows ran 03:53:06Z to 03:59:15Z). Delivering change: #2427, squash commit 8164deac5 (single parent 40b45182b). Host: darwin, go1.27.2, git 2.56.0; installed desk-tools and statusgen v1.0.42 built from 0b59c5c6, which contains 8164deac5 (git merge-base --is-ancestor exit 0) and is an ancestor of 8efe5579d. Admission: deskdispatch --check-verifier exit 0 before the first row and again before this write (binding below). Rows 1-7 ran as written with HOME, XDG_CONFIG_HOME, GOCACHE and TMPDIR pointed at a scratch dir outside the home, GOPROXY=off, KUBECONFIG=/dev/null. Row 9 read the dispatcher's local record store and made one read-only forge read of the claim ref; nothing was written to the forge.

Expected, derived from the brief before reading the tests: rows 1-7 exit 0 with the named PASS lines; row 8 exit 0 with every fixed-here routing corroborated; row 9 the newest dispatched record for this run is a `dispatched` line whose ref starts with its own claim key and `@`, and that key is HELD on the forge.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | Verify row 1, as written | exit 0 | exit 0; `ok` for deskdispatch (223.0s), deskclaim-ref (2.9s), deskkit (242.5s), deskkit/untrustcorpus (0.1s) | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 2 | Verify row 2, as written | exit 0; each listed refusal refused; valid records and every dispatcher identifier shape accepted | exit 0; grep prints `--- PASS: TestDispatchRecord_Refusals (0.00s)`; 66 PASS lines, 0 FAIL. Refusal subtests include tier_is_a_model_name, brief_exec_tier_fast, ref_of_another_claim_key, ref_without_@, ref_with_no_nonce, nonce_too_short, nonce_too_long, nonce_uppercase_hex, nonce_non-hex_char, effort_XL, field_holds_a_newline, unknown_event, brief_is_prose, brief_is_a_link, brief_is_markup, brief_has_RLO, brief_has_ZWSP, brief_has_LSEP, item_is_prose, branch_is_prose, repo_is_prose, session_is_prose, kit_outside_set; acceptance subtests include valid_dispatched_accepted, valid_released_accepted, brief_v1_id_accepted, brief_v2_id_accepted, pr_item_key_accepted, uuid_session_accepted | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 3 | Verify row 3, as written | exit 0; one dispatched line, claim_key equals the acquired key, ref prefixed by key and @, frontmatter fields match; dry run writes zero | exit 0; grep prints the row's PASS line; 8 PASS, 0 FAIL, subtests real_dispatch_writes_one_line and dry_run_writes_nothing among them (plus tier case canonicalisation, invalid UTF-8 brief id null, free text never recorded) | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 4 | Verify row 4, as written | exit 0; worktree ref equals record ref; two same-second dispatches give two refs, same claim_key, attempt_local 1 then 2; failing entropy gives null ref, WARNING, exit 0 | exit 0; grep prints the row's PASS line; subtests two_dispatches_two_refs and failing_entropy_leaves_null PASS (3 PASS, 0 FAIL). Test body read: clock fixed to 2026-10-06T14:15:02Z for both dispatches, a counting entropy reader, refs compared unequal, attempt_local checked as i+1, mint WARNING asserted on stderr | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 5 | Verify row 5, as written | exit 0; matching ref carried, non-matching null, no-op writes nothing, unwritable store keeps exit 0 | exit 0; grep prints `--- PASS: TestReleaseWritesReleasedRecord (0.45s)`; subtests matching_ref_is_carried, other_item's_ref_is_null, malformed_matching_ref_is_null, no-op_release_writes_nothing, unwritable_store_keeps_exit_0 PASS (6 PASS, 0 FAIL) | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 6 | Verify row 6, as written | exit 0; unwritable store: dispatch exits 0, WARNING printed, claim kept | exit 0; grep prints the row's PASS line (1 PASS, 0 FAIL). Test body read: the record path is made a directory, the record-write WARNING is asserted on stderr, and a claim release is asserted absent | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 7 | Verify row 7, as written | exit 0 | exit 0; grep prints `--- PASS: TestDispatchRecordsRunKey (1.67s)` | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 8 | Verify row 8, as written | exit 0; every consumers routing corroborated | exit 0 as written, but vacuous on merged main: `consumers: no brief files in the diff against 8efe5579d9253813835db650d45180eea76cf33e — nothing to corroborate`. Diagnostic with --base 40b45182b --brief desk-supervision/28: exit 0; `summary: 5 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing`; all 5 fixed-here entries CORROBORATED; the 2 follow-up and 3 out-of-scope entries UNCHECKED because their files are absent from the diff, which matches each stated routing | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 9 | Verify row 9, as written, right after this run's own dispatch | exit 0; jq prints true; deskclaim-ref show prints HELD and the same key | Met through a diagnostic keyed to this run. As written at 03:53:06Z the last line was this run's `dispatched` record (claim_key assay--desk-supervision--28, repo medici-finance/assay, kit verifier, brief_exec_tier strong, brief_effort M, model_stamp applied) and jq printed `true`, but deskclaim-ref show exited 6 because no forge token was exported in that shell. Re-run as written at 03:53:23Z and 03:53:36Z with a read token: jq printed `false`, exit 1, because another desk session's `released` line for a different claim key had been appended in between. Diagnostic at 03:53:36Z selecting the record whose dispatch_ref equals the home's assay.dispatchRef (1 matching line; sha256 of the two values equal): jq `true`, then `dispatch-claim: HELD assay--desk-supervision--28 … state=dispatched`, exit 0. The record's claim_key is the live claim on the forge | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |

Row 9 check-definition note: the store is shared by every desk session on the host, and any session's dispatch or release appends to it, so `tail -n 1` names this run's record only when no other write lands between the dispatch and the read. The property the row tests holds; the command needs to select the record by the worktree's assay.dispatchRef (or by claim_key and event) rather than by file position.

Risk-bearing value: frontmatter risk is present with all four answers no, irreversible: no, but the trigger fires on path (the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger for this repo). Enumerated over the delivering diff's record code at 8efe5579d: dispatchRecordMaxBytes = 256 (line 74), dispatchRefNonceBytes = 6 (line 77), dispatchRefTimeLayout = "20060102T150405Z" (line 80), claimKeyRe bound {1,226} (line 85), dispatchRefSuffixRe nonce width {12} (line 88), field regex bounds at lines 103-108, kit vocabulary at line 112, effort set S/M/L at line 290, file mode 0o600 at line 370, scanner max line 1024*1024 at line 396; the production entropy source is rand.Reader from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:173.
- RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex characters, the brief's definition exactly; a collision needs the same claim key, the same UTC second and the same 48 random bits, so for the few dispatches that can share one key-second the chance is about n^2/2^49; the 48 bits also keep a sha256 digest of the full ref from being recovered by enumerating keys and seconds, which is why the visibility rule needs the nonce. The source is crypto/rand (dispatch.go:173), and a read failure yields a null ref, never a weaker nonce (row 4 failing_entropy_leaves_null).
- RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 "@" + 16 timestamp characters + 1 "." + 12 nonce characters), so every ref minted from an accepted key fits dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74 (the brief's 256-byte per-field cap); the byte range excludes 0x40 "@" and space, so the key/suffix split is unambiguous.
- RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:370 — the same owner-only mode as the audit log (audit.go:341); the ref is local state under the visibility rule, so owner-only is right. The live store on this host reads -rw------- .
- Ranked last, not derived (reversible): scanner max line 1024*1024 at line 396 and the field regex bounds at lines 103-108 (a too-tight bound drops or nulls a field, fixed by an edit and a release). dispatchRefTimeLayout at line 80 is the brief's literal ISO-8601 basic form, not a tunable.

**VERIFY: PASS** — 9/9 rows meet Expect at 8efe5579d: rows 1-7 as written; row 8 exit 0 as written and corroborated in its --base form; row 9 through the diagnostic keyed to this run's dispatch_ref, because the as-written tail -n 1 raced a concurrent append (check-definition note above).
RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 48 bits from crypto/rand, per the brief's definition.
Verification-Attestation: medici-finance/assay#3005 run=c01f9cf22dc5bf321e07f81f2a3047986ef90cfd0a5f8abbf5c3424f110969e1 source=8efe5579d9253813835db650d45180eea76cf33e brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=any

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/...` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordsRunKey' "${TMPDIR:-/tmp}/b28-runkey.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
| 8 | `statusgen --consumers --root .` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
| 9 | `L=$(tail -n 1 "$HOME/.config/assay/dispatch-records.jsonl") && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=1 | sha256:2ed27c1421e6 | 2026-10-18 | assay-verifier-app[bot] @ 35c5ff08163b (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#3379 run=9ad2d1b80733ff089a7c31f28fb41ff87e38a36969124ccfe6f17c9b5bbbad72 source=35c5ff08163bd01a03cc907f6b3b5b5926e9795a brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

### Verifier re-run — 2026-10-18, assay-verifier-app[bot] (non-implementer), merged main 35c5ff081
Window: 2026-10-18T19:10:31Z to 2026-10-18T19:30Z. Delivering change: #2427, squash commit 8164deac5 (single parent 40b45182b), an ancestor of 35c5ff081. Host: darwin, go1.27.2, git 2.56.0, statusgen v1.0.49. Admission: deskdispatch --check-verifier exit 0 before the first row (binding below). The witness table above records rows 1-8 (check:ci) as could-not-run because its network-off sandbox is `unshare --net`, which darwin lacks; rows 1-7 were then run by hand, as written, under a macOS sandbox-exec profile denying outbound network except loopback (an external HTTPS probe under the same profile failed to connect), with GOFLAGS=-count=1, GOPROXY=off, KUBECONFIG=/dev/null and TMPDIR outside the home. Row 9 read the local record store and made one read-only forge read of the claim ref.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | Verify row 1, as written | exit 0 | exit 1, twice (19:11-19:18Z and 19:24-19:28Z). deskdispatch `ok`, deskkit `ok`, deskkit/untrustcorpus `ok`; deskclaim-ref `FAIL`: `--- FAIL: TestClaimReaderCompatibility/ordinary-global` and `/linked-global`, each `git -C: error: could not lock config file /dev/null: Operation not permitted`. Same failure with the network sandbox off. The failing test is not one of this brief's tests: the same test passes at 1afd2485c and fails from fa0403ed8 (#3286), which makes the shared git test fixture force GIT_CONFIG_GLOBAL to /dev/null so the test's own `config --global` step cannot write; CI build-test is red on main from fa0403ed8 on. A first run also failed TestWorkerShepherdPacketShowsOutsideValuesOnlyInCodeSpans in deskdispatch; that test passes with a short TMPDIR and fails with a long one at 1afd2485c too, so it depends on the length of the temp path and was not counted against this row | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 2 | Verify row 2, as written | exit 0; each listed refusal refused; valid records and every dispatcher identifier shape accepted | exit 0; grep prints `--- PASS: TestDispatchRecord_Refusals (0.00s)`; 66 PASS lines, 0 FAIL. Refusal subtests include tier_is_a_model_name, brief_exec_tier_fast, ref_of_another_claim_key, ref_without_@, ref_with_no_nonce, nonce_too_short, nonce_too_long, nonce_uppercase_hex, nonce_non-hex_char, effort_XL, field_holds_a_newline, unknown_event, brief_is_prose, brief_is_a_link, brief_is_markup, brief_has_RLO, brief_has_ZWSP, brief_has_LSEP, item_is_prose, branch_is_prose, repo_is_prose, session_is_prose, kit_outside_set; acceptance subtests include valid_dispatched_accepted, valid_released_accepted, brief_v1_id_accepted, brief_v2_id_accepted, pr_item_key_accepted, uuid_session_accepted | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 3 | Verify row 3, as written | exit 0; one dispatched line, claim_key equals the acquired key, ref prefixed by key and @, frontmatter fields match; dry run writes zero | exit 0; grep prints `--- PASS: TestDispatchRecordWrittenAtModelStamp (0.38s)`; 8 PASS, 0 FAIL, including real_dispatch_writes_one_line and dry_run_writes_nothing | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 4 | Verify row 4, as written | exit 0; worktree ref equals record ref; two same-second dispatches give two refs, same claim_key, attempt_local 1 then 2; failing entropy gives null ref, WARNING, exit 0 | exit 0; grep prints `--- PASS: TestDispatchRefRecordedInWorktree (0.27s)`; subtests two_dispatches_two_refs and failing_entropy_leaves_null PASS (3 PASS, 0 FAIL). Test body read: one fixed instant for both dispatches, refs compared unequal, attempt_local checked as i+1, mint WARNING asserted on stderr | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 5 | Verify row 5, as written | exit 0; matching ref carried, non-matching null, no-op writes nothing, unwritable store keeps exit 0 | exit 0; grep prints `--- PASS: TestReleaseWritesReleasedRecord (0.14s)`; subtests matching_ref_is_carried, other_item's_ref_is_null, malformed_matching_ref_is_null, no-op_release_writes_nothing, unwritable_store_keeps_exit_0 PASS (6 PASS, 0 FAIL) | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 6 | Verify row 6, as written | exit 0; unwritable store: dispatch exits 0, WARNING printed, claim kept | exit 0; grep prints `--- PASS: TestDispatchRecordFailureNeverFailsDispatch (0.09s)` (1 PASS, 0 FAIL) | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 7 | Verify row 7, as written | exit 0 | exit 0; grep prints `--- PASS: TestDispatchRecordsRunKey (0.16s)` | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 8 | Verify row 8, as written | exit 0; every consumers routing corroborated | exit 0 as written, but it judged only this run's uncommitted Evidence edit: `summary: 0 corroborated, 0 disproved, 10 unchecked`, each entry `unchanged since the merge-base`. Diagnostic with --base 40b45182b --brief desk-supervision/28: exit 0; `summary: 5 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing`; all 5 fixed-here entries CORROBORATED; the 2 follow-up and 3 out-of-scope entries UNCHECKED because their files are absent from the diff, which matches each stated routing | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 9 | Verify row 9, as written, right after this run's own dispatch | exit 0; jq prints true; deskclaim-ref show prints HELD and the same key | Met through a diagnostic keyed to this run. As written at 19:11:12Z: jq printed `false`, exit 1, because the last line was another desk session's `released` record for a different claim key (the witness row 9 agrees: fail exit=1). Diagnostic at 19:11:24Z selecting the record whose dispatch_ref equals the home's assay.dispatchRef: 1 matching line (event dispatched, claim_key assay--desk-supervision--28, repo medici-finance/assay, kit verifier, brief_exec_tier strong, brief_effort M, model_stamp applied; sha256 of the two refs equal), jq `true`, then `dispatch-claim: HELD assay--desk-supervision--28 … state=dispatched`, exit 0 | 2026-10-18 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |

Row 9 check-definition note (unchanged from the 2026-10-15 pass): the store is shared by every desk session on the host, so `tail -n 1` names this run's record only when no other write lands between the dispatch and the read; the command should select the record by the worktree's assay.dispatchRef.

Risk-bearing value: frontmatter risk is present with all four answers no, irreversible: no, but the trigger fires on path (statusgen --lint risk-files-crossread: the brief declares a file under tools/desk/internal/deskkit/, a security-path trigger). Enumerated over the delivering diff's record code at 35c5ff081 (only change to that file since the last pass: eded7ba6e, a process-runner wrapper in WorktreeDispatchRef, no literal changed): dispatchRecordMaxBytes = 256 (line 74), dispatchRefNonceBytes = 6 (line 77), dispatchRefTimeLayout = "20060102T150405Z" (line 80), claimKeyRe bound {1,226} (line 85), dispatchRefSuffixRe nonce width {12} (line 88), effort set S/M/L (line 290), file mode 0o600 (line 370), scanner max line 1024*1024 (line 396); production entropy rand.Reader from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:184.
- RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex, the brief's definition; a collision needs the same claim key, the same UTC second and the same 48 random bits (about n^2/2^49 for the few dispatches sharing one key-second), and the 48 bits keep a sha256 digest of the full ref from being recovered by enumerating keys and seconds.
- RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 "@" + 16 timestamp characters + 1 "." + 12 nonce characters), so every ref minted from an accepted key fits dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the byte range excludes "@" and space, so the key/suffix split is unambiguous.
- RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:370 — owner-only, as the audit log; the ref is local state under the visibility rule. The live store reads -rw------- .
- Ranked last, not derived (reversible): scanner max line at line 396; dispatchRefTimeLayout at line 80 is the brief's literal ISO-8601 basic form.

**VERIFY: FAIL** — row 1: exit 1 at 35c5ff081 because TestClaimReaderCompatibility (deskclaim-ref, not one of this brief's tests) fails from fa0403ed8 (#3286) on; rows 2-7 meet Expect as written, row 8 in its --base form, row 9 through the diagnostic keyed to this run's dispatch_ref. Status stays implemented; re-run after the claim-reader fixture regression is fixed on main.
Verification-Attestation: medici-finance/assay#3379 run=9ad2d1b80733ff089a7c31f28fb41ff87e38a36969124ccfe6f17c9b5bbbad72 source=35c5ff08163bd01a03cc907f6b3b5b5926e9795a brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

### Verifier re-run — 2026-10-21, assay-verifier-app[bot] (non-implementer), merged main c82a8c5f8
Window: 2026-10-21T20:19:05Z to 2026-10-21T20:34Z. Delivering change: #2427, squash commit 8164deac5, an ancestor of c82a8c5f8. Admission: deskdispatch --check-verifier exit 0 before the first row and again after this write (binding below). Rows 1-8 (check:ci) ran network-off in the local container assay-verify:go1.27-py (linux/arm64, go1.27.2, git 2.47.3) with --network none, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null, the source tree, its git dir and the Go module cache mounted read-only, a fresh tmpfs GOCACHE/TMPDIR/HOME, and a non-root uid. statusgen for row 8 was built inside the same container from this commit's own statusgen source. Row 9 (gate:model) ran on the host against the desk's local record store, with one read-only forge read of the claim ref.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | Verify row 1, as written | exit 0 | exit 0 (20:29:14Z-20:33:48Z); `ok` for deskdispatch (63.7s), deskclaim-ref (0.9s), deskkit (236.6s), deskkit/untrustcorpus. A first attempt (20:19:50Z) exited 1 only because the container uid had no passwd entry: TestOverrideIdentityResolvesRosterLogin (deskkit, not one of this brief's tests) reads u.Username after user.Current() errors and panics on a nil pointer. With a passwd entry for that uid added, the row ran as written and passed; the earlier claim-reader fixture failure is gone at this commit | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | Verify row 2, as written | exit 0; each listed refusal refused; valid records and every dispatcher identifier shape accepted | exit 0; grep prints `--- PASS: TestDispatchRecord_Refusals (0.01s)`; 66 PASS, 0 FAIL. Refusal subtests include tier_is_a_model_name, brief_exec_tier_fast, ref_of_another_claim_key, ref_without_@, ref_with_no_nonce, nonce_too_short, nonce_too_long, nonce_uppercase_hex, nonce_non-hex_char, effort_XL, field_holds_a_newline, unknown_event, brief_is_prose, brief_is_a_link, brief_is_markup, brief_has_RLO, brief_has_ZWSP, brief_has_LSEP, item_is_prose, branch_is_prose, repo_is_prose, session_is_prose, kit_outside_set; acceptance subtests include valid_dispatched_accepted, valid_released_accepted, brief_v1_id_accepted, brief_v2_id_accepted, pr_item_key_accepted, uuid_session_accepted | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | Verify row 3, as written | exit 0; one dispatched line, claim_key equals the acquired key, ref prefixed by key and @, frontmatter fields match; dry run writes zero | exit 0; grep prints `--- PASS: TestDispatchRecordWrittenAtModelStamp (0.15s)`; 8 PASS, 0 FAIL, including real_dispatch_writes_one_line and dry_run_writes_nothing | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | Verify row 4, as written | exit 0; worktree ref equals record ref; two same-second dispatches give two refs, same claim_key, attempt_local 1 then 2; failing entropy gives null ref, WARNING, exit 0 | exit 0; grep prints `--- PASS: TestDispatchRefRecordedInWorktree (0.16s)`; subtests two_dispatches_two_refs and failing_entropy_leaves_null PASS (3 PASS, 0 FAIL) | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | Verify row 5, as written | exit 0; matching ref carried, non-matching null, no-op writes nothing, unwritable store keeps exit 0 | exit 0; grep prints `--- PASS: TestReleaseWritesReleasedRecord (0.04s)`; subtests matching_ref_is_carried, other_item's_ref_is_null, malformed_matching_ref_is_null, no-op_release_writes_nothing, unwritable_store_keeps_exit_0 PASS (6 PASS, 0 FAIL), run as a non-root uid so the unwritable store is really unwritable | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 6 | Verify row 6, as written | exit 0; unwritable store: dispatch exits 0, WARNING printed, claim kept | exit 0; grep prints `--- PASS: TestDispatchRecordFailureNeverFailsDispatch (0.03s)` (1 PASS, 0 FAIL) | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 7 | Verify row 7, as written | exit 0 | exit 0; grep prints `--- PASS: TestDispatchRecordsRunKey (0.01s)` | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 8 | Verify row 8, as written | exit 0; every consumers routing corroborated | exit 0 as written on the clean tree, vacuous on merged main: `consumers: no brief files in the diff against c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a — nothing to corroborate`. Diagnostic with --base 40b45182b --brief desk-supervision/28: exit 0; `summary: 5 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing`; all 5 fixed-here entries CORROBORATED; the 2 follow-up and 3 out-of-scope entries UNCHECKED because their files are absent from the diff, which matches each stated routing | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 9 | Verify row 9, as written, right after this run's own dispatch | exit 0; jq prints true; deskclaim-ref show prints HELD and the same key | exit 0 as written at 20:19:16Z: the last line was another desk session's `dispatched` record (a review dispatch), jq printed `true`, and `dispatch-claim: HELD` named that same key, so the recorded claim_key was the live claim. Keyed diagnostic at 20:19:17Z selecting the record whose dispatch_ref equals this home's assay.dispatchRef: 1 matching line (event dispatched, claim_key assay--desk-supervision--28, repo medici-finance/assay, kit verifier, brief_exec_tier strong, brief_effort M, model_stamp applied, attempt_local 4), jq `true`, then `dispatch-claim: HELD assay--desk-supervision--28 … state=dispatched`, exit 0 | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Row 9 check-definition note (unchanged from earlier passes): `tail -n 1` names whatever record any desk session wrote last to the shared store; this pass it was another session's dispatch, so it passed as written, but the command should select by the worktree's assay.dispatchRef to name this run's record.

Risk-bearing value: frontmatter risk is present with all four answers no, irreversible: no, but the trigger fires on path (the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger). Enumerated over the record code at c82a8c5f8 (commits since the last pass touch only claim.go's alias checks; no record literal changed): dispatchRecordMaxBytes = 256 (dispatchrecord.go:74), dispatchRefNonceBytes = 6 (:77), dispatchRefTimeLayout = "20060102T150405Z" (:80), claimKeyRe bound {1,226} (:85), dispatchRefSuffixRe nonce width {12} (:88), effort set S/M/L (:290), file mode 0o600 (:370), scanner max line 1024*1024 (:396); production entropy dispatchEntropy = rand.Reader from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:187.
- RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex, the brief's definition; a collision needs the same claim key, the same UTC second and the same 48 random bits (about n^2/2^49 for the few dispatches sharing one key-second), and the 48 bits keep a sha256 digest of the full ref from being recovered by enumerating keys and seconds.
- RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 "@" + 16 timestamp characters + 1 "." + 12 nonce characters), so every ref minted from an accepted key fits dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the byte range excludes "@" and space, so the key/suffix split is unambiguous.
- RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:370 — owner-only, as the audit log; the ref is local state under the visibility rule. The live store reads -rw------- .
- Ranked last, not derived (reversible): scanner max line at :396; dispatchRefTimeLayout at :80 is the brief's literal ISO-8601 basic form.

**VERIFY: PASS** — 9/9 rows meet Expect at c82a8c5f8: rows 1-7 as written network-off (row 1 after giving the container uid a passwd entry), row 8 exit 0 as written and corroborated in its --base form, row 9 as written plus the diagnostic keyed to this run's dispatch_ref.
RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 48 bits from crypto/rand, per the brief's definition.
Verification-Attestation: medici-finance/assay#3960 run=807523dcf79492ca4797b43521da0c948407758b42d93f44eaab94149f014e0d source=c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier re-run: 2026-10-27, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main dda6c8c67d3bbdb185c16428609e6e11678ca63a

Window: 2026-10-27T21:29Z to 2026-10-27T22:50Z. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of dda6c8c67. Fail-first base: its single parent 40b45182b3c011cef823309c4e1c8d1aecbf6967, read from the forge. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (binding run d8de4e852abb, source dda6c8c67d3b, model claude-opus-5-5, tier strong; attestation issue #4661). The Verify table is unchanged since the 2026-10-21 pass. Commits since c82a8c5f8 change no record literal in tools/desk/internal/deskkit/dispatchrecord.go (5679492c1 adds LatestUsageDispatch with its own 1 MiB scanner at :434).

Rows 1-8 (check:ci) ran in a container bracket: the pinned verify-runner image (linux/amd64, go 1.27.2, digest below), --network none, GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, a non-root uid, the source tree, its git dir and the Go module cache mounted read-only, and a fresh GOCACHE and HOME. The bracket opened and closed on the host, and --bracket-digest reads verdict=match for both brackets below. Row 9 (gate:model, risk-bearing: its Expect names the live claim) ran on the host with --fail-first against the shared local record store. No forge token was exported into any row.

Bracket 1, rows 1-8 as written:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/...` | fail exit=1 sandbox=container-netns | sha256:a6e2a11841f3 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:7bfd420e0242 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:b082712fef78 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:3abd5c965e3c | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:f7470b44da73 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:87908054acf8 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordsRunKey' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:64131ff074c5 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
| 8 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:2914e8ff3988 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4661 run=d8de4e852abba491c1577b93b2ec3d605dc4f6a699c476fb20885d92ebcea287 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d8de4e852abba491c1577b93b2ec3d605dc4f6a699c476fb20885d92ebcea287 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a tree=sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935 witness=sha256:7bbbf3d5b0154d8339b4eb7030cb14c9298b34cae0fdcd73b1ceece143210949 opened=2026-10-27T21:32:51Z closed=2026-10-27T21:44:01Z before=receipt after=check-verifier

Bracket 2, row 1 re-run. The container uid had no passwd entry, which the 2026-10-21 pass found makes TestOverrideIdentityResolvesRosterLogin panic. This run mounted a passwd file with an entry for that uid and set GOFLAGS=-timeout=45m, because a same-environment diagnostic of row 1 at the default timeout hit the 10-minute go test limit under amd64 emulation. The command is unchanged. It still exits 1:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/...` | fail exit=1 sandbox=container-netns | sha256:ef62c2db6648 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4661 run=d8de4e852abba491c1577b93b2ec3d605dc4f6a699c476fb20885d92ebcea287 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d8de4e852abba491c1577b93b2ec3d605dc4f6a699c476fb20885d92ebcea287 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a tree=sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935 witness=sha256:d5eab36a28a76841335ab77bc10dad6a1bcce8ce0faeb2486950bc8c83701944 opened=2026-10-27T21:56:20Z closed=2026-10-27T22:14:27Z before=receipt after=check-verifier

Row 9, fail-first on the host:

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 9 | `L=$(tail -n 1 "$HOME/.config/assay/dispatch-records.jsonl") && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=6 | sha256:5483f2ea9a62 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) | base=40b45182b3c0 red rc=6 · head=dda6c8c67d3b |
Verification-Attestation: medici-finance/assay#4661 run=d8de4e852abba491c1577b93b2ec3d605dc4f6a699c476fb20885d92ebcea287 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect:

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | Verify row 1, as written | exit 0 | could-not-run green in the pinned runner image. Bracket 1: fail exit=1. Bracket 2 (passwd entry, GOFLAGS=-timeout=45m): fail exit=1. A same-environment `go test -json` diagnostic gives ok for deskdispatch (262.2s), deskclaim-ref (8.6s) and deskkit/untrustcorpus. deskkit FAILs only in TestReviewCallerFlow and TestReviewCallerRollback, whose nested TestReviewDriverParity prints `pr-monitor: jq not found`. The image has no jq (`command -v jq` finds nothing). These are not this brief's tests, and the gap is tracked at #4684 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | Verify row 2, as written | exit 0; listed refusals refused; valid records accepted | pass exit=0 in bracket 1 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | Verify row 3, as written | exit 0; one dispatched line; dry run writes zero | pass exit=0 in bracket 1 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | Verify row 4, as written | exit 0; worktree ref equals record ref | pass exit=0 in bracket 1 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | Verify row 5, as written | exit 0; matching ref carried, others null, unwritable store keeps exit 0 | pass exit=0 in bracket 1, non-root uid | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 6 | Verify row 6, as written | exit 0; unwritable store keeps dispatch exit 0 | pass exit=0 in bracket 1 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 7 | Verify row 7, as written | exit 0 | pass exit=0 in bracket 1 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 8 | Verify row 8, as written | exit 0; every consumers routing corroborated | pass exit=0 in bracket 1 | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 9 | Verify row 9, as written, right after this run's own dispatch | exit 0; jq prints true; deskclaim-ref show prints HELD and the same key | could-not-run as written: fail exit=6. At 21:44:50Z the last store line was another desk session's `dispatched` record and jq printed `true`, then `dispatch-claim: unverifiable: claim store for medici-finance/assay: the forge-ref store cannot be opened: no forge token: pass --token-file <0600 file> or set GH_TOKEN/GITHUB_TOKEN/GITLAB_TOKEN`, because rows carry no forge token. Fail-first: red at base rc=6, fail at head. The row reads host state, so base and head cannot differ. Keyed diagnostic, no credit, at 21:45:06Z-21:45:13Z: 1 line matches this home's assay.dispatchRef (event dispatched, claim_key assay--desk-supervision--28, repo medici-finance/assay, kit verifier, brief_exec_tier strong, brief_effort M, model_stamp applied, attempt_local 6), jq `true`, then with a read token by --token-file `dispatch-claim: HELD assay--desk-supervision--28 … state=dispatched`, exit 0. The first keyed attempt passed the wrong value to --token-file and failed authentication (exit 6); it was corrected and discarded | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Discarded attempts, disclosed: the bracket 1 row 1 failure and the bracket 2 re-run (both witnessed above); two row 1 diagnostics outside any witness (the first timed out at the 10-minute go test default under emulation, the second is quoted above); the mis-passed token file in the row 9 keyed diagnostic. --bracket-digest --credit read credit=could-not-check because the witness files sit outside a git work tree; the digests themselves match. No witness bytes were edited.

Risk-bearing value: frontmatter risk is all no, but the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger. Enumerated over the record code at dda6c8c67: dispatchRecordMaxBytes = 256 (dispatchrecord.go:74), dispatchRefNonceBytes = 6 (:77), dispatchRefTimeLayout = "20060102T150405Z" (:80), claimKeyRe bound {1,226} (:85), dispatchRefSuffixRe nonce width {12} (:88), effort set S/M/L (:290), file mode 0o600 (:370), scanner max line 1024*1024 (:396, :434); production entropy dispatchEntropy = rand.Reader from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:189.
RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex from crypto/rand (dispatch.go:189); a collision needs the same claim key, UTC second and 48 random bits (about n^2/2^49), and 48 bits keep a digest of the ref from being recovered by enumerating keys and seconds.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 "@" + 16 timestamp + 1 "." + 12 nonce), so every ref from an accepted key fits dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:370 — owner-only, matching the audit log; the live store reads -rw------- .
- Ranked last, not derived (reversible): scanner max line at :396 and :434; dispatchRefTimeLayout at :80 is the brief's literal ISO-8601 basic form.

**VERIFY: BLOCKED** — rows 2-8 pass as written in the network-off container bracket. Row 1 cannot go green in the pinned runner image, which lacks jq (#4684), and the failing tests are outside this brief. Row 9 as written needs a forge token that verifier rows never carry, its tail -n 1 names another session's record, and its host-state read cannot discriminate under fail-first. A keyed diagnostic shows this run's recorded claim_key HELD live on the forge. No failed obligation was observed. Clearing needs #4684 fixed and row 9 re-authored, which is a driver act.
### Non-implementer verifier re-run: 2026-10-29, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 4e09db53bd02a7c964b7f692fc99063b259a65f7

Window: 2026-10-29T20:11Z to 2026-10-29T20:31Z. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 4e09db53b. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (binding run 7ca00bff376a, source 4e09db53bd02, model claude-opus-5-5, tier strong; attestation issue #4874). The Verify table is unchanged since the 2026-10-27 run; commits since then change only the Context files: wording. No record literal in tools/desk/internal/deskkit/dispatchrecord.go moved. The 2026-10-27 row 1 blocker, the runner image without jq (#4684), is closed: the v1.0.65 image carries jq.

Rows 1-8 (check:ci) ran in one container bracket: the pinned verify-runner v1.0.65 image by digest (native linux/arm64, go 1.27.3, statusgen v1.0.65), --network none, --read-only root, GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, non-root uid 501 with a mounted passwd entry for it, the source tree, its git dir and the Go module cache mounted read-only, and a fresh GOCACHE and HOME. The home's git file was overlaid read-only with one pointing at the read-only git dir mount, so no git env override reached the rows. The bracket opened and closed on the host, and --bracket-digest reads verdict=match. Row 9 (gate:model) ran on the host against the shared local record store. No forge token was exported into any row.

Bracket 2, rows 1-8 as written:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/...` | pass exit=0 sandbox=container-netns | sha256:ab4eddbf3b17 | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:6efc5ef21150 | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:e2c0b7cbd283 | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:9e3ef4fa5b5d | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordsRunKey' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:ea17bdc72431 | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
| 8 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:2682f990cea0 | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:990acf905c2c34b48c8b0d29617559a6dbe14d82f4b795151a2c65000d52d3dd
Container-Image: sha256:55083b1293c9c57d20e5701ac41237445b4a93b9c5a7f9100f97477423f80053
Verification-Attestation: medici-finance/assay#4874 run=7ca00bff376a841b90ddf2e23467e98b1b8ddde349965d9ac50553ac6be6b2cc source=4e09db53bd02a7c964b7f692fc99063b259a65f7 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=7ca00bff376a841b90ddf2e23467e98b1b8ddde349965d9ac50553ac6be6b2cc source=4e09db53bd02a7c964b7f692fc99063b259a65f7 tree=sha256:990acf905c2c34b48c8b0d29617559a6dbe14d82f4b795151a2c65000d52d3dd witness=sha256:08b8427d8752ededb9e5a718b1db46eba11b17942be45e1c60455ee5ecd846f9 opened=2026-10-29T20:24:14Z closed=2026-10-29T20:27:56Z before=receipt after=check-verifier

Row 9, on the host:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 9 | `L=$(tail -n 1 "$HOME/.config/assay/dispatch-records.jsonl") && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=1 | sha256:2ed27c1421e6 | 2026-10-29 | assay-verifier-app[bot] @ 4e09db53bd02 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4874 run=7ca00bff376a841b90ddf2e23467e98b1b8ddde349965d9ac50553ac6be6b2cc source=4e09db53bd02a7c964b7f692fc99063b259a65f7 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect (the Date and Runner of each row are in the witness tables above, run on 2026-10-29 by assay-verifier-app[bot] @ 4e09db53bd02 as claude-opus-5-5 verifier):

- Row 1: Expect exit 0. Observed: pass exit=0 in bracket 2.
- Row 2: Expect exit 0; listed refusals refused; valid records accepted. Observed: pass exit=0 in bracket 2.
- Row 3: Expect exit 0; one dispatched line; dry run writes zero. Observed: pass exit=0 in bracket 2.
- Row 4: Expect exit 0; worktree ref equals record ref. Observed: pass exit=0 in bracket 2.
- Row 5: Expect exit 0; matching ref carried, others null, unwritable store keeps exit 0. Observed: pass exit=0 in bracket 2, non-root uid.
- Row 6: Expect exit 0; unwritable store keeps dispatch exit 0. Observed: pass exit=0 in bracket 2.
- Row 7: Expect exit 0. Observed: pass exit=0 in bracket 2.
- Row 8: Expect exit 0; every consumers routing corroborated. Observed: pass exit=0 in bracket 2.
- Row 9: Expect exit 0; jq prints true; deskclaim-ref show prints HELD and the same key. Observed: could-not-run as written: fail exit=1. At 20:28:07Z the last store line was another desk session's `released` record (claim_key at--pr-4782--security, dispatch_ref null), so jq -e printed false. Had it matched, deskclaim-ref show would still have had no forge token, as on 2026-10-27 (exit 6). Tracked at #4691. Keyed diagnostic, no credit, at 20:29:34Z-20:29:35Z: 1 store line matches this home's assay.dispatchRef (event dispatched, claim_key assay--desk-supervision--28, repo medici-finance/assay, kit verifier, brief_exec_tier strong, brief_effort M, model_stamp applied, attempt_local 7), jq `true` exit 0, then with a read token by --token-file `dispatch-claim: HELD assay--desk-supervision--28 … state=dispatched`, exit 0.

Discarded attempts, disclosed: bracket 1 (opened 2026-10-29T20:16:13Z, closed 20:21:02Z, verdict=match, witness sha256:1b6fe772) ran rows 1-8 with GIT_DIR and GIT_WORK_TREE set to the read-only mounts. Rows 2-7 passed, row 1 exited 1 and row 8 exited 2. Supplemental diagnostics, no credit, traced both to that env: tests that run git init under it tried to lock the read-only shared git config and were refused (the shared git dir was not changed), and statusgen clears GIT_DIR, so row 8 could not open the work tree's git file. Bracket 2 replaced the env with the read-only git file overlay and changed no command. Row 9 ran once, without --fail-first: its Expect reads host state and a live forge claim, and the 2026-10-27 run showed base and head cannot differ on it. No witness bytes were edited.

Risk-bearing value: frontmatter risk is all no, but the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger. Enumerated over the record code at 4e09db53b: dispatchRecordMaxBytes = 256 (dispatchrecord.go:74), dispatchRefNonceBytes = 6 (:77), dispatchRefTimeLayout = "20060102T150405Z" (:80), claimKeyRe bound {1,226} (:85), dispatchRefSuffixRe nonce width {12} (:88), effort set S/M/L (:290), directory mode 0o700 (:351), file mode 0o600 (:370), scanner max line 1024*1024 (:396, :434); production entropy dispatchEntropy = rand.Reader from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:189.
RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex from crypto/rand (dispatch.go:189); a collision needs the same claim key, UTC second and 48 random bits (about n^2/2^49), and 48 bits keep a digest of the ref from being recovered by enumerating keys and seconds.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 "@" + 16 timestamp + 1 "." + 12 nonce), so every ref from an accepted key fits dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:370 — owner-only, matching the audit log; the live store reads -rw------- .
- Ranked last, not derived (reversible): directory mode 0o700 at :351; scanner max line at :396 and :434; dispatchRefTimeLayout at :80 is the brief's literal ISO-8601 basic form.

**VERIFY: BLOCKED** — rows 1-8 pass as written in the network-off container bracket. Row 9 as written cannot pass: its tail -n 1 read another session's released record from the shared store, and it needs a forge token that verifier rows never carry (#4691). A keyed diagnostic shows this run's own record and its claim HELD live on the forge. No failed obligation was observed. Clearing needs row 9 re-authored (#4691), a driver act.

### Non-implementer verifier re-run: 2026-10-30, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 011f14965ef2cf173ee6be4ec3d4f319bb55ccae

Window: 2026-10-30T22:55Z to 2026-10-30T23:06Z. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 011f14965. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (binding run b6d2854c63ca, source 011f14965ef2, model claude-opus-5-5, tier strong; attestation issue #5060). The Verify table is unchanged since the 2026-10-29 run, and no file under tools/desk/internal/deskkit/dispatchrecord.go, tools/desk/cmd/deskdispatch or tools/desk/cmd/deskclaim-ref changed since 4e09db53b.

Rows 1-8 (check:ci) ran in one container bracket: the verify-runner v1.0.67 image by its linux/arm64 manifest digest (go 1.27.3, statusgen v1.0.67), --network none, --read-only root, GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, non-root uid 501 with a mounted passwd entry for it, the source tree, its git dir and the Go module cache mounted read-only, and a fresh GOCACHE and HOME on tmpfs. The home's git file was overlaid read-only with one pointing at the read-only git dir mount, so no git env override reached the rows. The bracket opened and closed on the host, and --bracket-digest reads verdict=match. Row 9 (gate:model) ran on the host against the shared local record store. No forge token was exported into any row.

Rows 1-8 as written:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/...` | pass exit=0 sandbox=container-netns | sha256:ad97beedcebe | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:5c4d9d436dd7 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:d94c533c6cff | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:237482445247 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:a9e50715c9a7 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordsRunKey' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:b23f5d6a14b1 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 8 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:2244f7a5f141 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:8efeda67ba2e48ea5955b3b46beac792fba116f581ab6029ab97c0c654ca294d
Container-Image: sha256:5fa242b9d02a5f769fe9d541f5a8ad33ae291e418a735617faf4812ef21e8629
Verification-Attestation: medici-finance/assay#5060 run=b6d2854c63ca06fdd64d30ffdb2efad4ea26951de40d97c369319f9c752cdd1b source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b6d2854c63ca06fdd64d30ffdb2efad4ea26951de40d97c369319f9c752cdd1b source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae tree=sha256:8efeda67ba2e48ea5955b3b46beac792fba116f581ab6029ab97c0c654ca294d witness=sha256:2505b8024c2f2810818197088210681eb19285d4d6e9f08218522a415779d3a2 opened=2026-10-30T22:57:47Z closed=2026-10-30T23:02:03Z before=receipt after=check-verifier

Row 9, on the host:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 9 | `L=$(tail -n 1 "$HOME/.config/assay/dispatch-records.jsonl") && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=6 | sha256:5483f2ea9a62 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5060 run=b6d2854c63ca06fdd64d30ffdb2efad4ea26951de40d97c369319f9c752cdd1b source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect (the Date and Runner of each row are in the witness tables above, run on 2026-10-30 by assay-verifier-app[bot] @ 011f14965ef2 as claude-opus-5-5 verifier). The per-row subtest listings come from one supplemental pass, no credit, of each row's go test command with its -v output kept, in the same image and mounts, at 23:03Z:

- Row 1: Expect exit 0. Observed: pass exit=0 in the bracket.
- Row 2: Expect exit 0; listed refusals refused; valid records accepted. Observed: pass exit=0 in the bracket. Supplemental: 66 PASS, 0 FAIL, including tier_is_a_model_name, brief_exec_tier_fast, ref_of_another_claim_key, ref_without_@, ref_with_no_nonce, nonce_too_short, nonce_too_long, nonce_uppercase_hex, nonce_non-hex_char, effort_XL, field_holds_a_newline, unknown_event, brief_is_prose, brief_is_a_link, brief_is_markup, brief_has_RLO, brief_has_ZWSP, brief_has_LSEP, item_is_prose, branch_is_prose, repo_is_prose, session_is_prose, kit_outside_set, valid_dispatched_accepted, valid_released_accepted.
- Row 3: Expect exit 0; one dispatched line; dry run writes zero. Observed: pass exit=0 in the bracket. Supplemental: 8 PASS, 0 FAIL, including real_dispatch_writes_one_line and dry_run_writes_nothing.
- Row 4: Expect exit 0; worktree ref equals record ref; same-second dispatches differ; failing entropy leaves null. Observed: pass exit=0 in the bracket. Supplemental: 3 PASS, 0 FAIL, two_dispatches_two_refs and failing_entropy_leaves_null.
- Row 5: Expect exit 0; matching ref carried, others null, no-op writes nothing, unwritable store keeps exit 0. Observed: pass exit=0 in the bracket, non-root uid. Supplemental: 6 PASS, 0 FAIL, matching_ref_is_carried, other_item's_ref_is_null, malformed_matching_ref_is_null, no-op_release_writes_nothing, unwritable_store_keeps_exit_0.
- Row 6: Expect exit 0; unwritable store keeps dispatch exit 0. Observed: pass exit=0 in the bracket. Supplemental: 1 PASS, 0 FAIL.
- Row 7: Expect exit 0. Observed: pass exit=0 in the bracket. Supplemental: 1 PASS, 0 FAIL.
- Row 8: Expect exit 0; every consumers routing corroborated by the implementation diff. Observed: pass exit=0 in the bracket. As written the row has no base, so that exit 0 does not itself judge the delivery. Supplemental, no credit, on the host against the delivering commit (--brief desk-supervision/28 --delivery 8164deac5a712b5209d8434ac3007857a001bd0b --base 40b45182b3c011cef823309c4e1c8d1aecbf6967): exit 0, 7 corroborated, 0 disproved, 3 unchecked. The 3 unchecked are out-of-scope routings the tool leaves to judgement; that commit does not touch the two that name files (killswitch.go, dispatch-claim.sh), and row 7 covers the runKey neighbour.
- Row 9: Expect exit 0; jq prints true; deskclaim-ref show prints HELD and the same key. Observed: could-not-run as written: fail exit=6 at 23:02:31Z. The last store line belonged to another live dispatch (claim_key assay--desk-supervision--36, event dispatched), so jq printed true for it, and deskclaim-ref show then stopped with `dispatch-claim: unverifiable: claim store for medici-finance/assay: the forge-ref store cannot be opened: no forge token`. Tracked at #4691. Keyed diagnostic, no credit, at 23:02:33Z-23:04:02Z: 1 store line matches this home's assay.dispatchRef (event dispatched, claim_key assay--desk-supervision--28, repo medici-finance/assay, kit verifier, brief_exec_tier strong, brief_effort M, model_stamp applied, attempt_local 8), jq true exit 0, then with a read token by --token-file `dispatch-claim: HELD assay--desk-supervision--28 …`, exit 0.

Discarded attempt, disclosed: the first container launch, inside this same bracket at 22:57:55Z, mounted the home at its host path under /private/tmp. On this OrbStack host that mount shows empty, and verifyrun refused before any row (`container admission refused; no Verify rows executed`, digest of an empty tree). The same verifyrun command then ran with the home at /work and the receipt unchanged. Row 9 ran once, without --fail-first: its Expect reads host state and a live forge claim, and no row carries a risk-bearing tag.

Risk-bearing value: frontmatter risk is all no, but the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger. Enumerated over the record code at 011f14965: dispatchRecordMaxBytes = 256 (dispatchrecord.go:74), dispatchRefNonceBytes = 6 (:77), dispatchRefTimeLayout = "20060102T150405Z" (:80), claimKeyRe bound {1,226} (:85), dispatchRefSuffixRe nonce width {12} (:88), identifier bounds at :103-:108, effort set S/M/L (:290), directory mode 0o700 (:351), file mode 0o600 (:370), scanner max line 1024*1024 (:396, :434); production entropy dispatchEntropy = rand.Reader from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:189.
RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex from crypto/rand (dispatch.go:189), the brief's definition; a collision needs the same claim key, UTC second and 48 random bits, and 48 bits keep a digest of the ref from being recovered by enumerating keys and seconds.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 "@" + 16 timestamp + 1 "." + 12 nonce), so every ref from an accepted key fits dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:370 — owner-only, matching the audit log under the brief's visibility rule; the live store reads -rw------- .
- Ranked last, not derived (reversible): directory mode 0o700 at :351; scanner max line at :396 and :434; identifier bounds at :103-:108 follow the brief's grammar; dispatchRefTimeLayout at :80 is the brief's literal ISO-8601 basic form.

**VERIFY: BLOCKED** — rows 1-8 pass as written in the network-off container bracket. Row 9 as written cannot pass: it needs a forge token that verifier rows never carry, and its tail -n 1 reads whichever session wrote last in the shared store (#4691). A keyed diagnostic shows this run's own record and its claim HELD live on the forge. No failed obligation was observed. Clearing needs row 9 re-authored (#4691), a driver act.

### Non-implementer verifier re-run: 2026-11-06, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main e9410e9e13540d3f9565de9d986334ea4b644bce

Window: 2026-11-06T16:31Z to 2026-11-06T16:37Z. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of e9410e9e1. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (binding run a9249b20fae8, source e9410e9e1354, model claude-opus-5-5, tier strong; attestation issue #5595). Since the 2026-10-30 run, 495185964 re-authored the commands of rows 1, 7, 8 and 9 (Expect and Class unchanged; it follows #4690 and #4691), and 41286ef4d and 8c40db095 changed dispatchrecord.go and deskdispatch (dispatch-instructions digest field and quoting).

Rows 1-8 (check:ci) ran in one container bracket: the verify-runner v1.0.75 image by its linux/arm64 manifest digest (go 1.27.3, git 2.56.0, jq present, statusgen v1.0.75), --network none, --read-only root, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null, non-root uid 501 with a mounted passwd entry, the source tree at /work, its git dir and the Go module cache mounted read-only, and a fresh GOCACHE and HOME on tmpfs. The home's git file was overlaid read-only with one pointing at the read-only git dir mount. The bracket opened and closed on the host, and --bracket-digest reads verdict=match. Row 9 (gate:model) ran on the host with --fail-first against the delivering commit's parent. No forge token was exported into any row.

Rows 1-8 as written:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:66f8e865812c | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:7c06b7ef15a1 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:09aee4d40684 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:3f0cadf34b81 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:8b4df5b4377c4fb7d4e183f13b2b7f41cccba1f7bbd7c321a8f88016d20a12c2
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5595 run=a9249b20fae880902e1999f0d3ca2fca0e5a32c1d959923011bbe141d045d9b0 source=e9410e9e13540d3f9565de9d986334ea4b644bce brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a9249b20fae880902e1999f0d3ca2fca0e5a32c1d959923011bbe141d045d9b0 source=e9410e9e13540d3f9565de9d986334ea4b644bce tree=sha256:8b4df5b4377c4fb7d4e183f13b2b7f41cccba1f7bbd7c321a8f88016d20a12c2 witness=sha256:a1e5975460a7c4ecd015eb69162020800b37264d453f692cbfd82e4fac9010d0 opened=2026-11-06T16:31:39Z closed=2026-11-06T16:36:18Z before=receipt after=check-verifier

Row 9, on the host:

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=6 | sha256:5483f2ea9a62 | 2026-11-06 | assay-verifier-app[bot] @ e9410e9e1354 (on-behalf-of human:ian) (forge-identity) | base=40b45182b3c0 red rc=6 · head=e9410e9e1354 |
Verification-Attestation: medici-finance/assay#5595 run=a9249b20fae880902e1999f0d3ca2fca0e5a32c1d959923011bbe141d045d9b0 source=e9410e9e13540d3f9565de9d986334ea4b644bce brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect (Date and Runner of each row are in the witness tables above: 2026-11-06, assay-verifier-app[bot] @ e9410e9e1354, claude-opus-5-5 verifier):

- Row 1: Expect exit 0. Observed: pass exit=0 in the bracket; as re-authored it runs the three packages uncached and requires all five delivered tests' PASS lines (count 5). jq is now in the pinned image, so the #4684 gap from 2026-10-27 no longer applies.
- Rows 2-6: Expect exit 0 with the listed refusals, single dispatched line, worktree ref, release ref and non-fatal store behaviour. Observed: pass exit=0 in the bracket for each, non-root uid.
- Row 7: Expect exit 0. Observed: pass exit=0 in the bracket; both anchored PASS lines found (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree).
- Row 8: Expect exit 0; every consumers routing corroborated by the implementation diff. Observed: pass exit=0 in the bracket, with --delivery pinned to the commit that added dispatchrecord.go and its parent as --base, requiring 0 disproved and at least 5 corroborated.
- Row 9: Expect exit 0; jq prints true; deskclaim-ref show prints the live claim for the same key. Observed: not run to completion, fail exit=6 at 16:36:31Z. The final stage stops with deskclaim-ref's unverifiable exit (6): the forge-ref claim store cannot be opened because verifier rows carry no forge token (#4691, open, read 2026-11-06 through deskread as the verifier App). Output digest sha256:5483f2ea9a62 equals the 2026-10-27 and 2026-10-30 runs' (the two earlier exit-6 stops), so the earlier stages are not the cause. Local diagnostic, no credit, no forge call: git config --get assay.dispatchRef returns assay--desk-supervision--28@20261106T162732Z.e3d511d937ad from this home's config.worktree; exactly 1 store line matches it (event dispatched, claim_key assay--desk-supervision--28, repo medici-finance/assay, kit verifier, brief_exec_tier strong, brief_effort M, model_stamp applied, attempt_local 10), and the row's jq -e prints true, exit 0. The re-authored selection by dispatchRef therefore resolves this run's own record, which fixes the tail -n 1 part of #4691; the forge-read part remains.

Fail-first: row 9 is the only row whose Command or Expect matches the risk-bearing pattern (its Expect names the live claim). Result: red at base 40b45182b3c0 (rc=6), fail at head. Both sides stop at the same forge-read stage, so the witness does not discriminate the delivery; this is the #4691 cause, not a regression.

Attempts, disclosed: one attempt, 16:31:35Z to 16:36:31Z, covers the container bracket for rows 1-8 and the host row-9 run back to back. No attempt was discarded. One of this run's own read-only Bash calls (a listing of the home's git config with a filtering grep) was refused by the writeguard because its pattern contained credential words; it was not retried or routed around, and no row depended on it.

Risk-bearing value: frontmatter risk is all no, but the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger. Enumerated over the record code at e9410e9e1: dispatchRecordMaxBytes = 256 (dispatchrecord.go:74), dispatchRefNonceBytes = 6 (:77), dispatchRefTimeLayout = "20060102T150405Z" (:80), claimKeyRe bound {1,226} (:85), dispatchRefSuffixRe nonce width {12} (:88), identifier bounds at :103-:108, effort set S/M/L (:296), directory mode 0o700 (:359), file mode 0o600 (:378), scanner max line 1024*1024 (:404, :442), dispatchInstructionsDigestRe {64} (dispatchinstructions.go:30); production entropy dispatchEntropy = rand.Reader from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:189.
RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex from crypto/rand (dispatch.go:189), matching dispatchRefSuffixRe's {12} at :88; a collision needs the same claim key, UTC second and 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 "@" + 16 timestamp + 1 "." + 12 nonce), so every ref from an accepted key fits dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log under the brief's visibility rule; the live store reads -rw------- .
- Ranked last, not derived (reversible): directory mode 0o700 at :359; scanner max line at :404 and :442; identifier bounds at :103-:108 follow the brief's grammar; dispatchRefTimeLayout at :80 is the brief's literal ISO-8601 basic form; dispatchInstructionsDigestRe {64} at dispatchinstructions.go:30 is the hex width of a SHA-256 digest.

**VERIFY: BLOCKED** — rows 1-8 pass as re-authored in the network-off container bracket. Row 9 now selects this run's own record (local stages pass), but its last stage needs a forge token that verifier rows never carry and exits 6 at both base and head (#4691). No failed obligation was observed. Clearing needs row 9's forge read moved to a lane an admitted row can use (#4691), a driver act.
### Non-implementer verifier re-run: 2026-11-10, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 612750a12406f19a96a83e6ea7687d794f772f9f

Window: 2026-11-10T05:46Z to 2026-11-10T05:52Z. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 612750a12. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (binding run 04a86fc4a2fc, source 612750a12406, model claude-opus-5-5, tier strong; attestation issue #5968). The Verify table is unchanged since the 2026-11-06 run. Between e9410e9e1 and 612750a12, no Go source under deskkit's dispatch-record and dispatch-instructions files, deskdispatch or deskclaim-ref changed. The only change in those paths is one line of deskdispatch's references/verifier-prompt.md.

Rows 1-8 (check:ci) ran in one container bracket with --rows 1,2,3,4,5,6,7,8, using the verify-runner v1.0.81 image.
- Image: pinned by its linux/arm64 manifest digest, resolved from the release's pinned index sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59. The index is named in release v1.0.81's verify-runner-image.txt, and that file's sha256 matches the release asset digest. The image carries go 1.27.3, git 2.56.0, jq 1.6 and statusgen v1.0.81.
- Sandbox: --network none, a --read-only root, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly and KUBECONFIG=/dev/null. Rows ran as non-root uid 501, with mounted passwd and group entries.
- Mounts: the source tree at /work; its git dir and a fresh module cache read-only. The open step downloaded that cache into a new empty directory, and the witness's Module-Cache line records its digest. GOCACHE, HOME and TMPDIR were on tmpfs. The home's git file was overlaid, read-only, with one that points at the read-only git dir mount.
- Limits: --timeout 30m per row. No row came near it.
- Bracket: opened and closed on the host. --bracket-digest reads verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1.

Row 9 (gate:model) ran on the host, with --fail-first against the delivering commit's parent. No forge credential was exported into any row.

Rows 1-8, as the bracket wrote them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:72a4ec93a5ba | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:b0c6dba74cf9 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:237482445247 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:f3847c0a3a2c | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:41ac76c853fbb5b5feebd9b1f302de531d879080e9dafe10b086691751de6f74
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5968 run=04a86fc4a2fc26cbdf33eda6c2c5227f8a4b80dd9ea343e7a6743c92fa3e0c95 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=04a86fc4a2fc26cbdf33eda6c2c5227f8a4b80dd9ea343e7a6743c92fa3e0c95 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:91cadf67916e6bf3d2fbc9f9288561d1da38158c291ac18057536e58c7fdb7ec opened=2026-11-10T05:46:56Z closed=2026-11-10T05:51:39Z before=receipt after=check-verifier

Row 9, on the host:

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=6 | sha256:5483f2ea9a62 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=40b45182b3c0 red rc=6 · head=612750a12406 |
Verification-Attestation: medici-finance/assay#5968 run=04a86fc4a2fc26cbdf33eda6c2c5227f8a4b80dd9ea343e7a6743c92fa3e0c95 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect. Every row's Date and Runner are in the witness tables above: 2026-11-10, assay-verifier-app[bot] @ 612750a12406, with a claude-opus-5-5 verifier.

- Row 1: Expect exit 0. Observed: pass exit=0 in the bracket, uncached (-count=1) across the three package trees. All five anchored PASS lines were counted (-eq 5).
- Rows 2-6: Expect exit 0, with the listed refusals, a single dispatched line, the worktree ref, the release ref, and record failure that never fails the dispatch. Observed: each passed exit=0 in the bracket, run as non-root uid 501.
- Row 7: Expect exit 0. Observed: pass exit=0 in the bracket. Both anchored PASS lines were found (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree).
- Row 8: Expect exit 0, with every consumers routing corroborated by the implementation diff. Observed: pass exit=0 in the bracket. --delivery was resolved to the commit that added dispatchrecord.go, with that commit's parent as --base. The summary reported 0 disproved and at least 5 corroborated.
- Row 9: Expect exit 0, jq printing true, and deskclaim-ref show printing HELD followed by the same key.
  - Observed: fail exit=6 at 05:51:55Z; the row did not complete.
  - Cause: exit 6 is deskclaim-ref's "unverifiable" code in its own exit contract. Its legacy forge-ref claim store needs a forge read, and admitted verifier rows carry no forge credential. That is #4691, which I read as open on 2026-11-10 as the verifier App.
  - Output digest sha256:5483f2ea9a62 equals the exit-6 stop of the 2026-11-06 run.
  - Local diagnostic, no credit, no forge call. git config --get assay.dispatchRef returns assay--desk-supervision--28@20261110T054312Z.b853413ee8d5 from this home's worktree config. Exactly 1 store line matches it: event dispatched, claim_key assay--desk-supervision--28, repo medici-finance/assay, kit verifier, brief_exec_tier strong, brief_effort M, model_stamp applied, attempt_local 11. The row's jq -e stage prints true with exit 0. So every local stage holds, and only the final forge read stops the row.

Fail-first: row 9 is the only row whose Command or Expect matches the risk-bearing pattern; its Expect names the live claim. Result: red at base 40b45182b3c0 (rc=6), fail at head. Both sides stop at the same forge-read stage, so this witness does not discriminate the delivery. That stop is the #4691 cause, not a regression.

Attempts: one attempt, 2026-11-10T05:46:39Z to 05:51:55Z, disposition credited. It covered the container bracket for rows 1-8, then the host run of row 9. No attempt was discarded.

Risk-bearing value: frontmatter risk is all no, but the delivering diff touches tools/desk/internal/deskkit/, which is a security-path trigger.

Enumerated literals in the record code at 612750a12 (unchanged since e9410e9e1):
- dispatchrecord.go: dispatchRecordMaxBytes = 256 (:74), dispatchRefNonceBytes = 6 (:77), dispatchRefTimeLayout = "20060102T150405Z" (:80), the claimKeyRe bound {1,226} (:85), the dispatchRefSuffixRe nonce width {12} (:88), identifier bounds (:103-:108), the effort set S/M/L (:296), directory mode 0o700 (:359), file mode 0o600 (:378) and the scanner max line 1024*1024 (:404, :442).
- dispatchinstructions.go: dispatchInstructionsDigestRe {64} (:30).
- Production entropy: dispatchEntropy = rand.Reader from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:189.

The top three, derived:

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes = 48 bits = 12 lowercase hex characters, read from crypto/rand (dispatch.go:189) through io.ReadFull in MintDispatchRef (:162-:166). That matches dispatchRefSuffixRe's {12} at :88. A collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce). So every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74. The key's byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires. The live store reads -rw------- .

The rest are reversible and ranked last, not derived: directory mode 0o700 at :359, the scanner max line at :404 and :442, and the identifier bounds at :103-:108, which follow the brief's grammar. dispatchRefTimeLayout at :80 is the brief's literal ISO-8601 basic form, and dispatchInstructionsDigestRe {64} at dispatchinstructions.go:30 is the hex width of a SHA-256 digest.

**VERIFY: BLOCKED** — rows 1-8 pass in the network-off container bracket. Row 9 passes every local stage, but its last stage needs a forge read that admitted verifier rows cannot make, and it exits 6 at both base and head (#4691). I observed no failed obligation. Clearing it is a driver act: move row 9's forge read to a lane an admitted row can use (#4691).
### Non-implementer verifier re-run: 2026-11-11, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main cb4946581f6e4a95d9aa8d896fae3d0741c14e77

Window: 2026-11-11T15:49Z to 2026-11-11T15:55Z, under desk-tools v1.0.82. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of cb4946581. Pre-work admission: `deskdispatch --check-verifier` exited 0 for this home and brief before any row, and again after the rows (binding run 1d680b518d37, source cb4946581f6e, model claude-opus-5-5, tier strong; attestation issue #6137). This run replaces the earlier 2026-11-11 dispatch, which the desk-tools upgrade invalidated (#6125); nothing from that run is reused.

What changed since the 2026-11-10 run (612750a12): the Verify table is byte-identical, and so are `dispatchrecord.go` and `dispatchinstructions.go`. In `deskclaim-ref`, `claim.go` now refuses whitespace in claim fields and holds legacy subject metadata. In `deskdispatch`, `claimKeyFor` now passes negotiated-work and colon-qualified item keys through unchanged. Both changes are on the plan's wake list.

Rows 1-8 (check:ci) ran in one container bracket with `--rows 1,2,3,4,5,6,7,8`, in the verify-runner v1.0.82 image.
- Image: pinned by its linux/arm64 manifest digest, taken from the index sha256:43db6da8cd159b2c822af62bb859f1a305637c066ea1a750df16dfd5d7b99563. Release v1.0.82's `verify-runner-image.txt` names that index, and the file's sha256 matches its line in the release `checksums.txt`. The image carries go 1.27.3, git 2.56.0, jq 1.6 and statusgen v1.0.82.
- Sandbox: `--network none`, a `--read-only` root, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly` and `KUBECONFIG=/dev/null`. Rows ran as non-root uid 501, with mounted passwd and group entries.
- Mounts: the source tree at the container work directory. The repository's git dir was mounted read-only at its own path, so the home's `.git` file resolves unchanged. A fresh module cache was mounted read-only: the open step downloaded it into a new empty directory, and the witness's Module-Cache line records its digest. GOCACHE, HOME and TMPDIR were on tmpfs.
- Limits: `--timeout 30m` per row. The whole bracket ran from 15:49:53Z to 15:55:02Z.
- Bracket: opened and closed on the host. `--bracket-digest` reads `verdict=match`, `span-lines=tree-digest:1,container-image:1,attestation:1`.

Row 9 (gate:model) ran on the host after the bracket closed, with `--fail-first` against the delivering commit's parent. No forge credential was exported into any row.

Rows 1-8, as the bracket wrote them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:0abdbee22d9f | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:e2c0b7cbd283 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:237482445247 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:8c3b68e65175 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:0ab0243b9bdf0f0a7acfd487ced068a6376d92b623b4a055e6eea136c9d1b6c2
Container-Image: sha256:7a90fa8c54ccd6770af558a6843bdf485584558e13221e07f8c62b75053e0046
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6137 run=1d680b518d374aa8724625c800ed13f48c9157101cd1701fc305b01f0037d6b7 source=cb4946581f6e4a95d9aa8d896fae3d0741c14e77 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1d680b518d374aa8724625c800ed13f48c9157101cd1701fc305b01f0037d6b7 source=cb4946581f6e4a95d9aa8d896fae3d0741c14e77 tree=sha256:0ab0243b9bdf0f0a7acfd487ced068a6376d92b623b4a055e6eea136c9d1b6c2 witness=sha256:802850c2b5a59b9fde156821ba2b3a1d388c83dd9525364344be8d8ef9b61622 opened=2026-11-11T15:49:53Z closed=2026-11-11T15:55:02Z before=receipt after=check-verifier

Row 9, on the host:

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=6 | sha256:5483f2ea9a62 | 2026-11-11 | assay-verifier-app[bot] @ cb4946581f6e (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=40b45182b3c0 red rc=6 · head=cb4946581f6e |
Verification-Attestation: medici-finance/assay#6137 run=1d680b518d374aa8724625c800ed13f48c9157101cd1701fc305b01f0037d6b7 source=cb4946581f6e4a95d9aa8d896fae3d0741c14e77 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect. Every row's Date and Runner cells are in the tables above: 2026-11-11, assay-verifier-app[bot] @ cb4946581f6e, with a claude-opus-5-5 verifier.

- Row 1: Expect exit 0. Observed: pass exit=0 in the bracket, uncached (`-count=1`) across the three package trees. The command's own assertion, that exactly five anchored PASS lines appear (`-eq 5`), held.
- Rows 2-6: Expect exit 0, plus each row's named behaviour: the listed refusals; a single `dispatched` line; the worktree ref; the `released` record; and a record failure that never fails the dispatch. Observed: each passed exit=0 in the bracket, run as non-root uid 501, with each row's anchored PASS line found.
- Row 7: Expect exit 0. Observed: pass exit=0 in the bracket. Both anchored PASS lines were found (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree).
- Row 8: Expect exit 0, with every `consumers:` routing corroborated by the implementation diff. Observed: pass exit=0 in the bracket. `--delivery` resolved to the commit that added `dispatchrecord.go` (8164deac5), with its parent as `--base`. The command's own assertion, a summary with 0 disproved and at least 5 corroborated, held.
- Row 9: Expect exit 0, jq printing `true`, and `deskclaim-ref show` printing `HELD` followed by the same key.
  - Observed: fail exit=6 at 15:55Z; the row did not complete.
  - Cause: exit 6 is `deskclaim-ref`'s unverifiable code. The legacy forge-ref claim store needs a forge read, and admitted verifier rows carry no forge credential. The tool's stderr says so: "the forge-ref store cannot be opened: no forge token". That is #4691, which I read as OPEN on 2026-11-11 as the verifier App.
  - The output digest, sha256:5483f2ea9a62, is the same exit-6 stop as the 2026-11-06 and 2026-11-10 runs.
  - Local diagnostic (no credit, no forge call), on the host, 2026-11-11, assay-verifier-app[bot] @ cb4946581f6e:
    - `git config --get assay.dispatchRef` returns `assay--desk-supervision--28@20261111T154620Z.f0e8bab1afb2` from this home's worktree config.
    - Exactly 1 store line matches it, with these fields: event `dispatched`, claim_key `assay--desk-supervision--28`, repo `medici-finance/assay`, kit `verifier`, brief `assay:assay:desk-supervision:28`, tier `strong`, brief_exec_tier `strong`, brief_effort `M`, model_stamp `applied`, attempt_local 12.
    - The row's `jq -e` stage prints `true` with exit 0.
  - Supplemental host observation (no acceptance credit), on the host, 2026-11-11, assay-verifier-app[bot] @ cb4946581f6e: I ran `deskclaim-ref show` for that key outside the row, with the verifier App's minted credential. It exited 0 and printed `HELD assay--desk-supervision--28`. So the recorded `claim_key` is the live claim, and the only thing the admitted row lacks is the credential.

Fail-first: row 9 is the only row whose Command or Expect matches the risk-bearing pattern; its Expect names the live claim. Result: red at base 40b45182b3c0 (rc=6), fail at head. Both sides stop at the same forge-read stage, so this witness does not discriminate the delivery. That stop is the #4691 cause, not a regression.

Attempts: one attempt, 2026-11-11T15:49:37Z to 2026-11-11T15:55:18Z, disposition credited. It covered the container bracket for rows 1-8, then the host run of row 9. No attempt was discarded.

Risk-bearing value: the frontmatter risk answers are all no, but the delivering diff touches `tools/desk/internal/deskkit/`, which is a security-path trigger. The record code at cb4946581 is unchanged from 612750a12, so the literals and their line numbers are unchanged.

Enumerated literals:
- `dispatchrecord.go`:
  - `dispatchRecordMaxBytes = 256` (:74)
  - `dispatchRefNonceBytes = 6` (:77)
  - `dispatchRefTimeLayout = "20060102T150405Z"` (:80)
  - the `claimKeyRe` bound `{1,226}` (:85)
  - the `dispatchRefSuffixRe` nonce width `{12}` (:88)
  - identifier bounds (:103-:108)
  - the effort set S/M/L (:296)
  - directory mode `0o700` (:359)
  - file mode `0o600` (:378)
  - the scanner's maximum line size, `1024*1024` (:404, :442)
- `dispatchinstructions.go`: `dispatchInstructionsDigestRe` `{64}` (:30).
- Production entropy: `dispatchEntropy = rand.Reader` from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:189.

The top three, derived:

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes is 48 bits, written as 12 lowercase hex characters. The bytes come from crypto/rand (dispatch.go:189) through `io.ReadFull` in MintDispatchRef (:163). That matches dispatchRefSuffixRe's `{12}` at :88 and the brief's definition. A collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce), so every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74. The key's byte range excludes "@" and space, so the key/suffix split is unambiguous. The new claimKeyFor pass-through for colon-qualified keys stays inside this range, because ":" (0x3A) is in it.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires. The live store reads `-rw-------`.

The rest are reversible and ranked last, not derived:
- directory mode `0o700` at :359
- the scanner's maximum line size at :404 and :442
- the identifier bounds at :103-:108, which follow the brief's grammar
- `dispatchRefTimeLayout` at :80, the brief's literal ISO-8601 basic form
- `dispatchInstructionsDigestRe` `{64}` at dispatchinstructions.go:30, the hex width of a SHA-256 digest

**VERIFY: BLOCKED** — 8/9 rows pass: rows 1-8 in the network-off container bracket. Row 9 passes every local stage, but its last stage needs a forge read that admitted verifier rows cannot make, and it exits 6 at both base and head (#4691). I observed no failed obligation. Clearing it is a driver act: move row 9's forge read to a lane an admitted row can use (#4691).
### Non-implementer verifier re-run: 2026-11-12, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 680102a0877755feab9ef85dc4e1d3f52a137a54

Window: 2026-11-12T19:55Z to 2026-11-12T20:01Z, under desk-tools v1.0.83. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 680102a08. Pre-work admission: `deskdispatch --check-verifier` exited 0 for this home and brief before any row, and again before landing (binding run 8e4b1edb6566, source 680102a08777, model claude-opus-5-5, tier strong; attestation issue #6286).

What changed since the 2026-11-11 run (cb4946581): the Verify table is byte-identical. So are the record code in `deskkit` (`dispatchrecord.go`, `dispatchinstructions.go`), `deskdispatch`'s `dispatchrecord.go` and `dispatchinstructions.go`, and all of `deskclaim-ref`. In `deskdispatch`, `dispatch.go`, `main.go`, `prompt.go`, `cli.go` and `exec.go` changed and `pickup.go` is new: claim hints, a pickup recheck before the claim, and the decision-gate port. Those are on the plan's wake list, which is why this re-run happened.

Rows 1-8 (check:ci) ran in one container bracket with `--rows 1,2,3,4,5,6,7,8`, in the verify-runner v1.0.83 image.
- Image: run by the index digest sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4, natively on linux/arm64. Release v1.0.83's `verify-runner-image.txt` names that digest, and the file's sha256 matches its line in the release `checksums.txt`. The image carries go 1.27.3, git 2.56.0, jq 1.6 and statusgen v1.0.83.
- Sandbox: the container flags the open step printed (`--network none`, a `--read-only` root, the module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`), plus `KUBECONFIG=/dev/null`. Rows ran as non-root uid 501, with mounted passwd and group entries.
- Mounts: the source tree at its own path as the work directory. The repository's git dir was mounted read-only at its own path, so the home's `.git` file resolves unchanged. A fresh module cache was mounted read-only: the open step downloaded it into a new empty directory, and the witness's Module-Cache line records its digest. GOCACHE, HOME and TMPDIR were on tmpfs.
- Limits: `--timeout 30m` per row. The whole bracket ran from 19:56:14Z to 20:00:39Z.
- Bracket: opened and closed on the host. `--bracket-digest` reads `verdict=match`, `span-lines=tree-digest:1,container-image:1,attestation:1`.

Row 9 (gate:model) ran on the host after the bracket closed, with `--fail-first` against the delivering commit's parent. No forge credential was exported into any row.

Rows 1-8, as the bracket wrote them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:0983b1018509 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:b0c6dba74cf9 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:237482445247 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:c415ee7cf323 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:f248930a0b58b0881b8dd4d1a4ee31e42201ff3a11b9e2dcc2f255b3264942b9
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6286 run=8e4b1edb6566df7a58ccd22380bf4af9e6e5331a39c78eabf176bc5662734002 source=680102a0877755feab9ef85dc4e1d3f52a137a54 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=8e4b1edb6566df7a58ccd22380bf4af9e6e5331a39c78eabf176bc5662734002 source=680102a0877755feab9ef85dc4e1d3f52a137a54 tree=sha256:f248930a0b58b0881b8dd4d1a4ee31e42201ff3a11b9e2dcc2f255b3264942b9 witness=sha256:6ca47072bf04cc6f1b2a49318d1b83432c72d7bc29a5b931d2c47fa383ab14e8 opened=2026-11-12T19:56:14Z closed=2026-11-12T20:00:39Z before=receipt after=check-verifier

Row 9, on the host:

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=6 | sha256:5483f2ea9a62 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=40b45182b3c0 red rc=6 · head=680102a08777 output=sha256:5483f2ea9a628ae0330bd849495342891b099a3121238dedf0354a26819189ae log=row-000001.log |
Verification-Attestation: medici-finance/assay#6286 run=8e4b1edb6566df7a58ccd22380bf4af9e6e5331a39c78eabf176bc5662734002 source=680102a0877755feab9ef85dc4e1d3f52a137a54 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect. Every row's Date and Runner cells are in the tables above: 2026-11-12, assay-verifier-app[bot] @ 680102a08777, with a claude-opus-5-5 verifier.

- Row 1: Expect exit 0. Observed: pass exit=0 in the bracket, uncached (`-count=1`) across the three package trees. The command's own assertion, that exactly five anchored PASS lines appear (`-eq 5`), held.
- Rows 2-6: Expect exit 0, plus each row's named behaviour: the listed refusals; a single `dispatched` line; the worktree ref; the `released` record; and a record failure that never fails the dispatch. Observed: each passed exit=0 in the bracket, run as non-root uid 501, with each row's anchored PASS line found.
- Row 7: Expect exit 0. Observed: pass exit=0 in the bracket. Both anchored PASS lines were found (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree).
- Row 8: Expect exit 0, with every `consumers:` routing corroborated by the implementation diff. Observed: pass exit=0 in the bracket. `--delivery` resolved to the commit that added `dispatchrecord.go` (8164deac5), with its parent as `--base`. The command's own assertion, a summary with 0 disproved and at least 5 corroborated, held.
- Row 9: Expect exit 0, jq printing `true`, and `deskclaim-ref show` printing `HELD` followed by the same key.
  - Observed: fail exit=6 at 20:01Z; the row did not complete.
  - Cause: exit 6 is `deskclaim-ref`'s unverifiable code. The legacy forge-ref claim store needs a forge read, and admitted verifier rows carry no forge credential. The tool's stderr says so: "the forge-ref store cannot be opened: no forge token". That is #4691, which I read as OPEN on 2026-11-12 as the verifier App.
  - The output digest, sha256:5483f2ea9a62, is the same exit-6 stop as the 2026-11-06, 2026-11-10 and 2026-11-11 runs.
  - Local diagnostic (no credit, no forge call), on the host, 2026-11-12, assay-verifier-app[bot] @ 680102a08777:
    - `git config --get assay.dispatchRef` returns `assay--desk-supervision--28@20261112T195153Z.421fe9a1f952` from this home's worktree config.
    - Exactly 1 store line matches it, with these fields: event `dispatched`, claim_key `assay--desk-supervision--28`, repo `medici-finance/assay`, kit `verifier`, brief `assay:assay:desk-supervision:28`, tier `strong`, brief_exec_tier `strong`, brief_effort `M`, model_stamp `applied`, attempt_local 13.
    - The row's `jq -e` stage prints `true` with exit 0.
  - Supplemental host observation (no acceptance credit), on the host, 2026-11-12, assay-verifier-app[bot] @ 680102a08777: I ran `deskclaim-ref show` for that key outside the row, with the verifier App's minted credential. It exited 0 and printed `HELD assay--desk-supervision--28`, owner house-verify-desk-20261112T183411Z, claimed at 2026-11-12T19:51:52Z. So the recorded `claim_key` is the live claim, and the only thing the admitted row lacks is the credential.

Fail-first: row 9 is the only row whose Command or Expect matches the risk-bearing pattern; its Expect names the live claim. Result: red at base 40b45182b3c0 (rc=6), fail at head. Both sides stop at the same forge-read stage, so this witness does not discriminate the delivery. That stop is the #4691 cause, not a regression.

Attempts: one attempt, 2026-11-12T19:55:54Z to 2026-11-12T20:01:19Z. It covered the container bracket for rows 1-8, then the host run of row 9. No attempt was discarded.

Risk-bearing value: the frontmatter risk answers are all no, but the delivering diff touches `tools/desk/internal/deskkit/`, which is a security-path trigger. The record code in `deskkit` at 680102a08 is byte-identical to cb4946581, so its literals and line numbers are unchanged. Only the production entropy binding moved, within `dispatch.go`.

Enumerated literals:
- `dispatchrecord.go`:
  - `dispatchRecordMaxBytes = 256` (:74)
  - `dispatchRefNonceBytes = 6` (:77)
  - `dispatchRefTimeLayout = "20060102T150405Z"` (:80)
  - the `claimKeyRe` bound `{1,226}` (:85)
  - the `dispatchRefSuffixRe` nonce width `{12}` (:88)
  - identifier bounds (:103-:108)
  - the effort set S/M/L (:296)
  - directory mode `0o700` (:359)
  - file mode `0o600` (:378)
  - the scanner's maximum line size, `1024*1024` (:404, :442)
- `dispatchinstructions.go` (deskkit): `dispatchInstructionsDigestRe` `{64}` (:30).
- Production entropy: `dispatchEntropy io.Reader = rand.Reader` from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:203 (was :189).

The top three, derived:

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes is 48 bits, written as 12 lowercase hex characters. The bytes come from crypto/rand (dispatch.go:203) through `io.ReadFull` in MintDispatchRef (:163). That matches dispatchRefSuffixRe's `{12}` at :88 and the brief's definition. A collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce), so every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74. The key's byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires. The live store reads `-rw-------`.

The rest are reversible and ranked last, not derived:
- directory mode `0o700` at :359
- the scanner's maximum line size at :404 and :442
- the identifier bounds at :103-:108, which follow the brief's grammar
- `dispatchRefTimeLayout` at :80, the brief's literal ISO-8601 basic form
- `dispatchInstructionsDigestRe` `{64}` at dispatchinstructions.go:30, the hex width of a SHA-256 digest

**VERIFY: BLOCKED** — 8/9 rows pass: rows 1-8 in the network-off container bracket. Row 9 passes every local stage, but its last stage needs a forge read that admitted verifier rows cannot make, and it exits 6 at both base and head (#4691). I observed no failed obligation. Clearing it is a driver act: move row 9's forge read to a lane an admitted row can use (#4691).

### Non-implementer verifier re-run: 2026-11-14, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 48e6fddbec36ccf2e2b9e5da720244c450796021

Window: 2026-11-14T00:40Z to 2026-11-14T00:49Z, under desk-tools v1.0.83. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 48e6fddbe. Pre-work admission: `deskdispatch --check-verifier` exited 0 for this home and brief before any row, and again before landing (binding run 7f49e5dea9ab, source 48e6fddbec36, model claude-opus-5-5, tier strong; attestation issue #6460).

What changed since the 2026-11-12 run (680102a08): the Verify table is byte-identical. So are the record code in `deskkit` (`dispatchrecord.go`, `dispatchrecord_test.go`, `dispatchinstructions.go`), `deskdispatch`'s `dispatchrecord.go`, `dispatchrecord_test.go` and `dispatchinstructions.go`, and all of `deskclaim-ref`. In `deskdispatch`, `dispatch.go` now reads the human gate from the brief an item key names (#6173, new `briefkey.go`), `brief.go` changed only in a comment, and `worktree.go` calls the shared `deskkit` worktree-prefix rule. In `deskkit`, forge, ready-backstop, session-name and worktree-prefix code changed. Those are on the plan's wake list, which is why this re-run happened.

Rows 1-8 (check:ci) ran in one container bracket with `--rows 1,2,3,4,5,6,7,8`, in the verify-runner v1.0.83 image.
- Image: run by the index digest sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4, natively on linux/arm64. It carries go 1.27.3, git 2.56.0 and statusgen v1.0.83.
- Sandbox: the container flags the open step printed (`--network none`, a `--read-only` root, the module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`), plus `KUBECONFIG=/dev/null`, all capabilities dropped and no-new-privileges. Rows ran as non-root uid 501, with mounted passwd and group entries.
- Mounts: the source tree read-only at its own path as the work directory. The repository's git dir was mounted read-only at its own path, so the home's `.git` file resolves unchanged. A fresh module cache was mounted read-only: the open step downloaded it into a new empty directory, and the witness's Module-Cache line records its digest. GOCACHE, HOME and TMPDIR were on tmpfs.
- Limits: `--timeout 30m` per row. The bracket opened at 00:44:45Z and closed at 00:48:01Z.
- Bracket: opened and closed on the host. `--bracket-digest` reads `verdict=match`, `span-lines=tree-digest:1,container-image:1,attestation:1`. The home's `git status --porcelain` was empty after the container step and after the close step.

Row 9 (gate:model) ran on the host after the bracket closed, with `--fail-first` against the delivering commit's parent. No forge credential was exported into any row.

Rows 1-8, as the bracket wrote them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:3cda04decba5 | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:5bce90c570fd | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:237482445247 | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:a9e50715c9a7 | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:c415ee7cf323 | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:7d04515fc1312b886caf67a8c15a983515f2798b2db96a0d9af223653ad34265
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6460 run=7f49e5dea9ab33a55843f623ad1b7a22f27457835e342c384116da67e019a973 source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=7f49e5dea9ab33a55843f623ad1b7a22f27457835e342c384116da67e019a973 source=48e6fddbec36ccf2e2b9e5da720244c450796021 tree=sha256:7d04515fc1312b886caf67a8c15a983515f2798b2db96a0d9af223653ad34265 witness=sha256:fe678796a38b99a98acdc36d9531c8a20e1ad80fea49f1237ca365cdd65c6728 opened=2026-11-14T00:44:45Z closed=2026-11-14T00:48:01Z before=receipt after=check-verifier

Row 9, on the host:

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=6 | sha256:5483f2ea9a62 | 2026-11-14 | assay-verifier-app[bot] @ 48e6fddbec36 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=40b45182b3c0 red rc=6 · head=48e6fddbec36 output=sha256:5483f2ea9a628ae0330bd849495342891b099a3121238dedf0354a26819189ae log=row-000001.log |
Verification-Attestation: medici-finance/assay#6460 run=7f49e5dea9ab33a55843f623ad1b7a22f27457835e342c384116da67e019a973 source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect. Every row's Date and Runner cells are in the tables above: 2026-11-14, assay-verifier-app[bot] @ 48e6fddbec36, with a claude-opus-5-5 verifier.

- Row 1: Expect exit 0. Observed: pass exit=0 in the bracket, uncached (`-count=1`) across the three package trees. The command's own assertion, that exactly five anchored PASS lines appear (`-eq 5`), held.
- Rows 2-6: Expect exit 0, plus each row's named behaviour: the listed refusals; a single `dispatched` line; the worktree ref; the `released` record; and a record failure that never fails the dispatch. Observed: each passed exit=0 in the bracket, run as non-root uid 501, with each row's anchored PASS line found.
- Row 7: Expect exit 0. Observed: pass exit=0 in the bracket. Both anchored PASS lines were found (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree).
- Row 8: Expect exit 0, with every `consumers:` routing corroborated by the implementation diff. Observed: pass exit=0 in the bracket. `--delivery` resolved to the commit that added `dispatchrecord.go` (8164deac5), with its parent as `--base`. The command's own assertion, a summary with 0 disproved and at least 5 corroborated, held.
- Row 9: Expect exit 0, jq printing `true`, and `deskclaim-ref show` printing `HELD` followed by the same key.
  - Observed: fail exit=6 at 00:48Z; the row did not complete.
  - Cause: exit 6 is `deskclaim-ref`'s unverifiable code. The legacy forge-ref claim store needs a forge read, and admitted verifier rows carry no forge credential. The retained base log carries the tool's line "the forge-ref store cannot be opened". That is #4691, which I read as OPEN on 2026-11-14 as the verifier App.
  - The output digest, sha256:5483f2ea9a62, is the same exit-6 stop as the 2026-11-06, 2026-11-10, 2026-11-11 and 2026-11-12 runs.
  - Local diagnostic (no credit, no forge call), on the host, 2026-11-14, assay-verifier-app[bot] @ 48e6fddbec36:
    - `git config --get assay.dispatchRef` returns `assay--desk-supervision--28@20261114T003735Z.647a4c77c024` from this home's worktree config.
    - Exactly 1 store line matches it, with these fields: event `dispatched`, claim_key `assay--desk-supervision--28`, repo `medici-finance/assay`, kit `verifier`, brief `assay:assay:desk-supervision:28`, tier `strong`, brief_exec_tier `strong`, brief_effort `M`, model_stamp `applied`, attempt_local 15.
    - The row's `jq -e` stage prints `true` with exit 0. The store file reads `-rw-------`.
  - Supplemental host observation (no acceptance credit), on the host, 2026-11-14, assay-verifier-app[bot] @ 48e6fddbec36: I ran `deskclaim-ref show` for that key outside the row, with the verifier App's minted credential. The first two tries exited 6 on a forge read timeout ("gitcore: list: context deadline exceeded"); the third, at 00:50Z, exited 0 and printed `HELD assay--desk-supervision--28`, owner house-verify-desk-20261113T220934Z, state dispatched. So the recorded `claim_key` is the live claim, and the only thing the admitted row lacks is the credential.

Fail-first: row 9 is the only row whose Command or Expect matches the risk-bearing pattern; its Expect names the live claim. Result: red at base 40b45182b3c0 (rc=6), fail at head. Both sides stop at the same forge-read stage, so this witness does not discriminate the delivery. That stop is the #4691 cause, not a regression.

Attempts: one attempt, 2026-11-14T00:40:47Z to 2026-11-14T00:48:24Z. It covered the container bracket for rows 1-8, then the host run of row 9. No attempt was discarded.

Risk-bearing value: the frontmatter risk answers are all no, but the delivering diff touches `tools/desk/internal/deskkit/`, which is a security-path trigger. The record code in `deskkit` at 48e6fddbe is byte-identical to 680102a08, so its literals and line numbers are unchanged, and the production entropy binding is still at `dispatch.go:203`.

Enumerated literals:
- `dispatchrecord.go`:
  - `dispatchRecordMaxBytes = 256` (:74)
  - `dispatchRefNonceBytes = 6` (:77)
  - `dispatchRefTimeLayout = "20060102T150405Z"` (:80)
  - the `claimKeyRe` bound `{1,226}` (:85)
  - the `dispatchRefSuffixRe` nonce width `{12}` (:88)
  - identifier bounds (:103-:108)
  - the effort set S/M/L (:296)
  - directory mode `0o700` (:359)
  - file mode `0o600` (:378)
  - the scanner's maximum line size, `1024*1024` (:404, :442)
- `dispatchinstructions.go` (deskkit): `dispatchInstructionsDigestRe` `{64}` (:30).
- Production entropy: `dispatchEntropy io.Reader = rand.Reader` from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:203.

The top three, derived:

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes is 48 bits, written as 12 lowercase hex characters. The bytes come from crypto/rand (dispatch.go:203) through `io.ReadFull` in MintDispatchRef (:163). That matches dispatchRefSuffixRe's `{12}` at :88 and the brief's definition. A collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce), so every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74. The key's byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires. The live store reads `-rw-------`.

The rest are reversible and ranked last, not derived:
- directory mode `0o700` at :359
- the scanner's maximum line size at :404 and :442
- the identifier bounds at :103-:108, which follow the brief's grammar
- `dispatchRefTimeLayout` at :80, the brief's literal ISO-8601 basic form
- `dispatchInstructionsDigestRe` `{64}` at dispatchinstructions.go:30, the hex width of a SHA-256 digest

**VERIFY: BLOCKED** — 8/9 rows pass: rows 1-8 in the network-off container bracket. Row 9 passes every local stage, but its last stage needs a forge read that admitted verifier rows cannot make, and it exits 6 at both base and head (#4691). I observed no failed obligation. Clearing it is a driver act: move row 9's forge read to a lane an admitted row can use (#4691).

### Non-implementer verifier re-run: 2026-11-18, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 9c845402c8c00d7c14bda75cd5222fff907fd05d

Window: 2026-11-18T16:59Z to 2026-11-18T17:25Z, under desk-tools and statusgen v1.0.87. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 9c845402c. Pre-work admission: `deskdispatch --check-verifier` exited 0 for this home and brief before any row, and again before landing. The binding is run 8253f8469ebc, source 9c845402c8c0, model claude-opus-5-5, tier strong; the attestation issue is #6951.

What changed since the 2026-11-14 run (48e6fddbe):
- Unchanged: the Verify table, byte for byte. The record code is also byte-identical: `deskkit`'s `dispatchrecord.go`, `dispatchrecord_test.go` and `dispatchinstructions.go`; `deskdispatch`'s `dispatchrecord.go`, `dispatchrecord_test.go` and `brief.go`; and `deskclaim-ref`'s `claim.go`.
- Changed: `deskdispatch/dispatch.go` and other `deskkit` files, which are on the plan's wake list. The verify-runner image moved to v1.0.87. `gitcore` changed: 1c9de34e2 (2026-11-16) makes scoped remote reads refuse command-priority config. That change matters to row 1 below.

Rows 1-8 (check:ci) ran in one container bracket with `--rows 1,2,3,4,5,6,7,8`, in the verify-runner v1.0.87 image.
- Image: run by the index digest sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1, natively on linux/arm64. It carries go 1.27.4, git 2.56.1 and statusgen v1.0.87.
- Sandbox: the container flags the open step printed (`--network none`, a `--read-only` root, the module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`). On top of those: `KUBECONFIG=/dev/null`, all capabilities dropped, and no-new-privileges. Rows ran as non-root uid 501, with mounted passwd and group entries.
- Mounts:
  - The source tree was mounted read-only at its own path, as the work directory.
  - The repository's git dir was mounted read-only at its own path, so the home's `.git` file resolves unchanged.
  - A fresh module cache was mounted read-only. The open step downloaded it into a new empty directory, and the witness's Module-Cache line records its digest.
  - GOCACHE and HOME were on tmpfs. In this bracket, /tmp was a host directory outside the home rather than tmpfs, so a failing row's own files could be inspected afterwards.
- Limits: `--timeout 30m` per row. The bracket opened at 17:10:55Z and closed at 17:22:39Z.
- Bracket: opened and closed on the host. `--bracket-digest` reads `verdict=match`, `span-lines=tree-digest:1,container-image:1,attestation:1`; with `--credit` it reads `credit=could-not-check`, because the witness file sits outside a work tree. The home's `git status --porcelain` was empty after the container step and after the close step.

Row 9 (gate:model) ran on the host after the bracket closed, as `--rows 9`. No forge credential was exported into any row.

Rows 1-8, as the bracket wrote them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:9ae18b3098b6 | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:42e7817d9809 | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:adda8bbd379d | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:78811cccad2d | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:75203d2298c5 | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:2ded1bc2b15c8ec9dd8a3fa08a545caa03889f4360b13d60c31e628b8a9b2715
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6951 run=8253f8469ebce4ffc767028036cfcd2f8920f2022b7ae7a21fb154220748e08e source=9c845402c8c00d7c14bda75cd5222fff907fd05d brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=8253f8469ebce4ffc767028036cfcd2f8920f2022b7ae7a21fb154220748e08e source=9c845402c8c00d7c14bda75cd5222fff907fd05d tree=sha256:2ded1bc2b15c8ec9dd8a3fa08a545caa03889f4360b13d60c31e628b8a9b2715 witness=sha256:139abec06b11f4a7c51c9f0f72f50eb908e7a1137da6f2eedfc52cdc4e86e138 opened=2026-11-18T17:10:55Z closed=2026-11-18T17:22:39Z before=receipt after=check-verifier

Row 9, on the host:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=2 | sha256:fc410c817892 | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6951 run=8253f8469ebce4ffc767028036cfcd2f8920f2022b7ae7a21fb154220748e08e source=9c845402c8c00d7c14bda75cd5222fff907fd05d brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect. Every row's Date and Runner cells are in the tables above: 2026-11-18, assay-verifier-app[bot] @ 9c845402c8c0, with a claude-opus-5-5 verifier.

- Row 1: Expect exit 0. Observed: fail exit=1 in the bracket; the chained `go test` exited non-zero, so the PASS-line count never ran.
  - Disposition: could-not-run (instrument), not FAIL.
  - Cause: statusgen's admitted-row environment always sets `GIT_CONFIG_COUNT=2`, carrying two grep keys (`admittedRowEnv`, statusgen/verifieradmission.go, since #2324). Since 1c9de34e2, gitcore's scoped remote reads refuse while any command-priority config is set. So every test in the three package trees that reads a fixture origin fails closed with "origin could be changed by worktree-scope or include config … command-priority config (GIT_CONFIG_COUNT, GIT_CONFIG_PARAMETERS or GIT_CONFIG) is set".
  - Supplemental diagnostic, no credit: in the same image and sandbox, I ran the row's `go test` in a copy of the admitted row environment (fresh HOME and TMPDIR, statusgen's Git variables).
    - Result: 16 tests outside this brief failed, in `deskdispatch` (resume, rework and cross-repository verifier tests) and `deskkit` (work-source, origin-slug, beacon-store and attestation tests).
    - The row's five anchored PASS lines were all present (count 5).
    - Removing only `GIT_CONFIG_COUNT` and its keys turns green all nine origin-reading tests I bisected: three in `deskdispatch` and six in `deskkit`.
    - Two bisected tests stayed red without it (`TestBeaconStoreConcurrentProcessesPreserveFields`, `TestAttestCaseVariantRoot`). They came from the diagnostic's own TMPDIR on a case-insensitive host directory. They did not occur with TMPDIR on tmpfs: the same `go test` with no Git variables passed every package (rc 0) earlier today. I did not bisect the other five `deskdispatch` failures (resume and rework).
  - None of the failing tests is one of the five record tests this row counts. The record code is byte-identical to the 2026-11-14 run, where row 1 passed.
- Rows 2-6: Expect exit 0, plus each row's named behaviour: the listed refusals; a single `dispatched` line; the worktree ref; the `released` record; and a record failure that never fails the dispatch. Observed: each passed exit=0 in the bracket, run as non-root uid 501, with each row's anchored PASS line found.
- Row 7: Expect exit 0. Observed: pass exit=0 in the bracket. Both anchored PASS lines were found (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree).
- Row 8: Expect exit 0, with every `consumers:` routing corroborated by the implementation diff. Observed: pass exit=0 in the bracket. `--delivery` resolved to the commit that added `dispatchrecord.go` (8164deac5), with its parent as `--base`. The command's own assertion held: a summary with 0 disproved and at least 5 corroborated.
- Row 9: Expect exit 0, jq printing `true`, and `deskclaim-ref show` printing `HELD` followed by the same key.
  - Observed: fail exit=2 at 17:24Z, output sha256:fc410c817892; the row did not complete.
  - Disposition: could-not-run (instrument), not FAIL.
  - Cause: an admitted run now gives each row a fresh, empty HOME (`admittedRowDirs`). The row's second stage reads `$HOME/.config/assay/dispatch-records.jsonl`, which that HOME does not hold, so `jq` exits 2. With an empty HOME, the same stage reproduces exit 2 ("Could not open file"). The last stage's forge read is still #4691, which I read as OPEN on 2026-11-18 as the verifier App.
  - Local diagnostic (no credit, no forge call), on the host, 2026-11-18, assay-verifier-app[bot] @ 9c845402c8c0:
    - `git config --get assay.dispatchRef` returns `assay--desk-supervision--28@20261118T165557Z.487b482ba5ac` from this home's worktree config.
    - Exactly 1 line in the verifier's own store matches it. Its fields: event `dispatched`, claim_key `assay--desk-supervision--28`, repo `medici-finance/assay`, kit `verifier`, brief `assay:assay:desk-supervision:28`, tier `strong`, brief_exec_tier `strong`, brief_effort `M`, model_stamp `applied`, attempt_local 18.
    - The row's `jq -e` stage prints `true` with exit 0. The store file reads `-rw-------`.

Fail-first: not owed, because the frontmatter risk answers are all no. I first tried `--fail-first --delivering-commit 8164deac5a71` on row 9. statusgen refused it with exit 2 before any row ran: `GIT_CONFIG_COUNT` from the declared verifier Git environment selects a native Git profile its library read does not qualify. I kept that environment unchanged. Row 9 then ran in the declared host lane, `--rows 9`.

Attempts:
- Attempt 1, 2026-11-18T16:59:12Z to 2026-11-18T17:04:40Z: the container bracket for rows 1-8, with /tmp on tmpfs. Row 1 fail exit=1; rows 2-8 pass. Its bracket closed with `verdict=match`. Discarded (superseded): I re-ran it so row 1's own output could be inspected. Its witness is not landed.
- Attempt 2, 2026-11-18T17:10:17Z to 2026-11-18T17:24:35Z: the container bracket for rows 1-8 above, then the host run of row 9. Uncredited (credit-unchecked).

Risk-bearing value: the frontmatter risk answers are all no, but the delivering diff touches `tools/desk/internal/deskkit/`, which is a security-path trigger. The record code in `deskkit` at 9c845402c is byte-identical to 48e6fddbe, so its literals and line numbers are unchanged. The production entropy binding moved one line, to `dispatch.go:204`.

Enumerated literals:
- `dispatchrecord.go`:
  - `dispatchRecordMaxBytes = 256` (:74)
  - `dispatchRefNonceBytes = 6` (:77)
  - `dispatchRefTimeLayout = "20060102T150405Z"` (:80)
  - the `claimKeyRe` bound `{1,226}` (:85)
  - the `dispatchRefSuffixRe` nonce width `{12}` (:88)
  - identifier bounds (:103-:108)
  - the effort set S/M/L (:296)
  - directory mode `0o700` (:359)
  - file mode `0o600` (:378)
  - the scanner's maximum line size, `1024*1024` (:404, :442)
- `dispatchinstructions.go` (deskkit): `dispatchInstructionsDigestRe` `{64}` (:30).
- Production entropy: `dispatchEntropy io.Reader = rand.Reader` from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:204.

The top three, derived:

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes is 48 bits, written as 12 lowercase hex characters. The bytes come from crypto/rand (dispatch.go:204) through `io.ReadFull` in MintDispatchRef (:163). That matches dispatchRefSuffixRe's `{12}` at :88 and the brief's definition. A collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce), so every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74. The key's byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires. The live store reads `-rw-------`.

The rest are reversible and ranked last, not derived:
- directory mode `0o700` at :359
- the scanner's maximum line size at :404 and :442
- the identifier bounds at :103-:108, which follow the brief's grammar
- `dispatchRefTimeLayout` at :80, the brief's literal ISO-8601 basic form
- `dispatchInstructionsDigestRe` `{64}` at dispatchinstructions.go:30, the hex width of a SHA-256 digest

**VERIFY: BLOCKED** — 7/9 rows pass: rows 2-8 in the network-off container bracket. Row 1 could not run as an instrument check, because statusgen's admitted-row `GIT_CONFIG_COUNT` trips gitcore's command-priority refusal in tests outside this brief; this brief's five named tests passed. Row 9 could not run: an admitted row's fresh HOME hides the record store, and its forge read is #4691. I observed no failed obligation. Clearing it needs the statusgen/gitcore conflict resolved, and row 9 re-authored as a driver act (#4691).

### Non-implementer verifier re-run: 2026-11-19, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 62a6169dc364b3d2968b0ab3144c70eac9743778

Window: 2026-11-19T02:00Z to 2026-11-19T02:13Z, under desk-tools and statusgen v1.0.87. Delivering change: #2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 62a6169dc. Pre-work admission: `deskdispatch --check-verifier` exited 0 for this home and brief before any row, and again after the bracket closed, before row 9. The binding is run 0c8952d3d321, source 62a6169dc364, model claude-opus-5-5, tier strong; the attestation issue is #7111.

What changed since the 2026-11-18 run (9c845402c):
- Unchanged: the Verify table, byte for byte. The record code is also byte-identical: `deskkit`'s `dispatchrecord.go`, `dispatchrecord_test.go` and `dispatchinstructions.go`; `deskdispatch`'s `dispatchrecord.go`, `dispatchrecord_test.go` and `brief.go`; and everything under `deskclaim-ref`.
- Changed: `deskdispatch/dispatch.go`, where the cross-repository verifier now resolves its tracking target once (`verifierTrackingTarget`) before it claims. The production entropy binding stays at line 204.
- The installed statusgen is still v1.0.87, so its admitted-row environment still sets `GIT_CONFIG_COUNT=2` (statusgen/verifieradmission.go:184). That is #7007, which I read as OPEN on 2026-11-19.

Rows 1-8 (check:ci) ran in one container bracket with `--rows 1,2,3,4,5,6,7,8`, in the verify-runner v1.0.87 image.
- Image: run by the index digest sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1, natively on linux/arm64. It carries go 1.27.4, git 2.56.1 and statusgen v1.0.87.
- Sandbox: the container flags the open step printed (`--network none`, a `--read-only` root, the module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`). On top of those: `KUBECONFIG=/dev/null`, all capabilities dropped, no-new-privileges, and the declared verifier Git environment. Rows ran as non-root uid 501, with mounted passwd and group entries.
- Mounts: the source tree read-only at its own path, as the work directory; the repository's git dir read-only at its own path, so the home's `.git` file resolves unchanged; the fresh module cache read-only (the open step downloaded it into a new empty directory, and the witness's Module-Cache line records its digest). /tmp, HOME and GOCACHE were tmpfs. Every mount used the `--mount type=bind,...,readonly` form.
- Limits: `--timeout 30m` per row. The bracket opened at 02:01:01Z and closed at 02:07:09Z.
- Bracket: opened and closed on the host. `--bracket-digest` reads `verdict=match`, `span-lines=tree-digest:1,container-image:1,attestation:1`. With `--credit --source 62a6169dc364b3d2968b0ab3144c70eac9743778` it reads `credit=could-not-check`, because the witness file sits outside a work tree. The home's `git status --porcelain` was empty after the container step and after the close step.

Rows 1-8, as the bracket wrote them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:077b81000f8c | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:f024f7ad38bc | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:237482445247 | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:70039187ed38 | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:7cfc256c7b4590e7e5b1a9f54296a203f927f0f91b9585705d579af019d71098
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7111 run=0c8952d3d321521f660ee0f9335acf7756e3a250385c2b995157188bfec71a57 source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=0c8952d3d321521f660ee0f9335acf7756e3a250385c2b995157188bfec71a57 source=62a6169dc364b3d2968b0ab3144c70eac9743778 tree=sha256:7cfc256c7b4590e7e5b1a9f54296a203f927f0f91b9585705d579af019d71098 witness=sha256:40a75106ec746d9712c5f2e3586d0337938082e951d5e36b1e6c8273f76197fb opened=2026-11-19T02:01:01Z closed=2026-11-19T02:07:09Z before=receipt after=check-verifier

Row 9 (gate:model) ran on the host after the bracket closed, as `--rows 9`, at 02:08:12Z. No forge credential was exported into any row.

Row 9, on the host:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=2 | sha256:6c141c50c616 | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7111 run=0c8952d3d321521f660ee0f9335acf7756e3a250385c2b995157188bfec71a57 source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Observed against Expect. Every row's Date and Runner cells are in the tables above: 2026-11-19, assay-verifier-app[bot] @ 62a6169dc364, with a claude-opus-5-5 verifier.

- Row 1: Expect exit 0. Observed: fail exit=1 in the bracket; the chained `go test` exited non-zero, so the PASS-line count never ran.
  - Disposition: could-not-run (instrument), not FAIL.
  - Cause: #7007, unchanged since the 2026-11-18 run. statusgen's admitted-row environment always sets `GIT_CONFIG_COUNT=2` with two grep keys (statusgen/verifieradmission.go:184-186). gitcore's scoped remote reads refuse while any command-priority config is set, so every test in the three package trees that reads a fixture origin fails closed with "remote URL could be changed by config the repository-local reader does not merge: command-priority config (GIT_CONFIG_COUNT, GIT_CONFIG_PARAMETERS or GIT_CONFIG) is set".
  - Supplemental diagnostic, no credit, 2026-11-19T02:07Z to 02:12Z: in the same image, sandbox, mounts and tmpfs layout, I ran the row's `go test` twice in parallel, once with statusgen's admitted Git variables and once with the same variables minus `GIT_CONFIG_COUNT` and its keys.
    - With them: rc 1. 22 top-level tests failed, none of them this brief's: 8 in `deskdispatch` (TestResumeRealAllocator, four TestRework* tests, TestCrossVerifierClaimsTracking, TestCrossRepoDispatchExecution, TestCrossRepoClaimRootOrigin) and 14 in `deskkit` (origin-slug, sibling, cross-repository verifier and work-source tests). `deskclaim-ref` passed. The row's five anchored PASS lines were all present (count 5).
    - Without them: rc 0. Every package passed, and the five anchored PASS lines were present (count 5).
  - So the only thing that separates red from green here is the instrument's own injected variable. The record code is byte-identical to the 2026-11-14 run, where row 1 passed.
- Rows 2-6: Expect exit 0, plus each row's named behaviour: the listed refusals; a single `dispatched` line; the worktree ref; the `released` record; and a record failure that never fails the dispatch. Observed: each passed exit=0 in the bracket, run as non-root uid 501, with each row's anchored PASS line found.
- Row 7: Expect exit 0. Observed: pass exit=0 in the bracket. Both anchored PASS lines were found (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree).
- Row 8: Expect exit 0, with every `consumers:` routing corroborated by the implementation diff. Observed: pass exit=0 in the bracket. `--delivery` resolved to the commit that added `dispatchrecord.go` (8164deac5), with its parent 40b45182b as `--base`. The command's own assertion held: a summary with 0 disproved and at least 5 corroborated.
- Row 9: Expect exit 0, jq printing `true`, and `deskclaim-ref show` printing `HELD` followed by the same key.
  - Observed: fail exit=2 at 02:08Z, output sha256:6c141c50c616; the row did not complete.
  - Disposition: could-not-run (instrument), not FAIL.
  - Cause: an admitted run gives each row a fresh, empty HOME, so the row's second stage cannot open the record store under HOME and `jq` exits 2. With an empty HOME the same stage reproduces exit 2 ("Could not open file"). The same empty-HOME class is #7103. The last stage's forge read is still #4691, which I read as OPEN on 2026-11-19 as the verifier App.
  - Local diagnostic (no credit, no forge call), on the host, 2026-11-19, assay-verifier-app[bot] @ 62a6169dc364:
    - `git config --get assay.dispatchRef` returns `assay--desk-supervision--28@20261119T015621Z.2f4e985709ce` from this home's worktree config.
    - Exactly 1 line in the verifier's own store matches it. Its fields: event `dispatched`, claim_key `assay--desk-supervision--28`, repo `medici-finance/assay`, kit `verifier`, brief `assay:assay:desk-supervision:28`, tier `strong`, brief_exec_tier `strong`, brief_effort `M`, model_stamp `applied`, attempt_local 19.
    - The row's `jq -e` stage prints `true` with exit 0. The store file reads `-rw-------`.

Fail-first: not owed. The frontmatter risk answers are all no, and no row carries a risk-bearing, live, mutating or end-to-end tag. I still tried it on row 9, under the declared verifier Git environment, and statusgen refused both times with exit 2 before any row ran:
- `--fail-first --base 40b45182b3c011cef823309c4e1c8d1aecbf6967`: "--base ... is refused: it is not the merge-base of HEAD and origin/main, and the witness records no delivering commit; an older base is accepted only as the parent of a recorded --delivering-commit".
- The same with `--delivering-commit 8164deac5a712b5209d8434ac3007857a001bd0b`: "it cannot be read through the library read path (native discovery/config/shallow environment profile): GIT_CONFIG_COUNT is set in the environment, which selects a native Git profile the library does not qualify". That is #6851. I kept the environment unchanged.

Attempts:
- Attempt 1, 2026-11-19T02:00:41Z to 2026-11-19T02:08:16Z: the container bracket for rows 1-8 above, then the host run of row 9. Uncredited (credit-unchecked). The two fail-first refusals ran no row and are not attempts.

Risk-bearing value: the frontmatter risk answers are all no, but the delivering diff touches `tools/desk/internal/deskkit/`, which is a security-path trigger. The record code in `deskkit` at 62a6169dc is byte-identical to 9c845402c, so its literals and line numbers are unchanged. The production entropy binding is still at `dispatch.go:204`.

Enumerated literals:
- `dispatchrecord.go`:
  - `dispatchRecordMaxBytes = 256` (:74)
  - `dispatchRefNonceBytes = 6` (:77)
  - `dispatchRefTimeLayout = "20060102T150405Z"` (:80)
  - the `claimKeyRe` bound `{1,226}` (:85)
  - the `dispatchRefSuffixRe` nonce width `{12}` (:88)
  - identifier bounds (:103-:108)
  - the effort set S/M/L (:296)
  - directory mode `0o700` (:359)
  - file mode `0o600` (:378)
  - the scanner's maximum line size, `1024*1024` (:404, :442)
- `dispatchinstructions.go` (deskkit): `dispatchInstructionsDigestRe` `{64}` (:30).
- Production entropy: `dispatchEntropy io.Reader = rand.Reader` from crypto/rand @ tools/desk/cmd/deskdispatch/dispatch.go:204.

The top three, derived:

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes is 48 bits, written as 12 lowercase hex characters. The bytes come from crypto/rand (dispatch.go:204) through `io.ReadFull` in MintDispatchRef (:163). That matches dispatchRefSuffixRe's `{12}` at :88 and the brief's definition. A collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce), so every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74. The key's byte range excludes "@" and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires. The live store reads `-rw-------`.

The rest are reversible and ranked last, not derived:
- directory mode `0o700` at :359
- the scanner's maximum line size at :404 and :442
- the identifier bounds at :103-:108, which follow the brief's grammar
- `dispatchRefTimeLayout` at :80, the brief's literal ISO-8601 basic form
- `dispatchInstructionsDigestRe` `{64}` at dispatchinstructions.go:30, the hex width of a SHA-256 digest

**VERIFY: BLOCKED** — 7/9 rows pass: rows 2-8 in the network-off container bracket. Row 1 could not run as an instrument check: statusgen's admitted-row `GIT_CONFIG_COUNT` trips gitcore's command-priority refusal in 22 tests outside this brief (#7007); this brief's five named tests passed, and the same run without that variable is green. Row 9 could not run: an admitted row's fresh HOME hides the record store, and its forge read is #4691. I observed no failed obligation. Clearing it needs #7007 fixed in a released statusgen, and row 9 re-authored as a driver act (#4691).

### Non-implementer verifier re-run: 2026-11-25, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main b03d8dace34d491cf14b46e9d9d96243a7a3b752

This run replaces the 2026-11-24 run, whose Evidence never landed (medici-finance/assay#7610). Rows 1-8 (check:ci) ran in one network-off container bracket with `--rows 1,2,3,4,5,6,7,8`. The closed witness, as the bracket wrote it:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:37df52d8bd62 | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:997d9f6532f5 | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:bc4c23e73fba | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:c92a66505ca3 | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:007edb0104afa72e62bfc880083c700fecec91a78f95c845b3652ce5953c6cae
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7645 run=c87d075337fe4bd23479483bae3d8bb1f665bbd334dd8eab0aabb461cb921423 source=b03d8dace34d491cf14b46e9d9d96243a7a3b752 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c87d075337fe4bd23479483bae3d8bb1f665bbd334dd8eab0aabb461cb921423 source=b03d8dace34d491cf14b46e9d9d96243a7a3b752 tree=sha256:007edb0104afa72e62bfc880083c700fecec91a78f95c845b3652ce5953c6cae witness=sha256:5a02915871deae835a68e431b7e436beba44389f2b392789ab2525a82fd4c2e9 opened=2026-11-25T01:51:13Z closed=2026-11-25T02:00:18Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=2 | sha256:b6cb8e120cd7 | 2026-11-25 | assay-verifier-app[bot] @ b03d8dace34d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7645 run=c87d075337fe4bd23479483bae3d8bb1f665bbd334dd8eab0aabb461cb921423 source=b03d8dace34d491cf14b46e9d9d96243a7a3b752 brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Row 9 (gate:model) ran on the host after the bracket closed, as `--rows 9`, from 02:00:37Z to 02:00:41Z. The table above is the witness verifyrun appended. No forge credential was exported into any row.

Run context. Window 2026-11-25T01:51Z to 02:01Z, desk-tools and statusgen v1.0.94, git 2.56.1, darwin arm64 host. Delivering change: medici-finance/assay#2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of b03d8dace. Pre-work admission: `deskdispatch --check-verifier` exited 0 for this home and brief before any row (source b03d8dace34d, model claude-opus-5-5, tier strong, attestation issue medici-finance/assay#7645; the attestation run value appears only in the tool-written lines above), and again after this Evidence edit.

Container lane for rows 1-8:
- Image: verify-runner v1.0.94 by index digest sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a, native linux/arm64.
- Sandbox: the flags the open step printed (`--network none`, a `--read-only` root, a fresh module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`), plus all capabilities dropped, no-new-privileges, `KUBECONFIG=/dev/null` and the declared verifier Git environment. Rows ran as the host's non-root uid with mounted passwd and group entries.
- Mounts: the home read-only at its own path as the work directory; the repository's git dir read-only at its own path; the receipt read-only; exec-enabled tmpfs for /tmp, HOME and GOCACHE; only the witness directory writable. No credential directory was mounted.
- Bracket: opened 01:51:13Z, container 01:52:10Z to 01:59:59Z, closed 02:00:18Z. `--bracket-digest` reads `verdict=match` (`span-lines=tree-digest:1,container-image:1,attestation:1`) on the scratch witness and on the block pasted above. With `--credit --source b03d8dace34d491cf14b46e9d9d96243a7a3b752` it reads `credit=could-not-check` on the scratch witness (not inside a work tree) and `credit=not-credited` on the pasted block (an uncommitted line has no author). The home's `git status --porcelain` was empty before the open step and after the close step.
- `statusgen verifyrun --check` on this brief: 8 pass, 1 fail, 0 could-not-run/missing, of 9 Verify rows.

What changed since the last landed run (2026-11-19, 62a6169dc):
- Unchanged: the Verify table (rederived from base, 9 rows, none author-added), and the record literals in deskkit dispatchrecord.go and dispatchinstructions.go. deskkit dispatchrecord.go only gained WorktreeReviewLeaseIdentity, appended after the last literal, so every literal line number below is the same.
- Changed, deskdispatch dispatchrecord.go: recordClaimNamespace writes two more worktree keys beside assay.runKey and assay.dispatchRef; the ref mint no longer takes the command options; review kits record their session through ResolveSessionName.
- Changed, deskclaim-ref: release removes only the identified holder's observed lease revision; claims gained a review-run field (see the visibility observation below); new tests include TestLateReleasePreservesSuccessor and the lease-identity tests.
- Changed, deskdispatch dispatch.go, brief-to-PR handoff path (commit 82c1b2df57, 2026-11-21, "Resume a worker brief checkout for its pull request"). Observation against Task 3 (lines 166-170: a record-write failure NEVER fails a dispatch whose claim and worktree stand) and the Context rule at lines 110-113 (a mint failure lets the dispatch proceed with `dispatch_ref` null). On a handoff, tools/desk/cmd/deskdispatch/dispatch.go:727-738 returns Unverifiable when the record append, the assay.runKey write or the assay.dispatchRef write fails, and :534-535 returns Unverifiable when the handoff's ref mint came back empty. The code comment at :727-728 says the order is deliberate: the resumed worker must not see a PR key before its record exists. The non-handoff path still only warns (deskdispatch dispatchrecord.go:35-45 and :89-94, dispatch.go:610-631). Row 6 covers only the non-handoff path, so no Verify row exercises this divergence and it does not change any row result. Tracked by medici-finance/assay#7654.
- Changed, visibility. Review dispatches now mint the ref before the claim (dispatch.go:456-460) and pass it as `--review-run` (dispatch.go:1475-1476). deskclaim-ref claim.go withReviewRun (:160-170), called from acquire, progress and steal (:231, :312, :394), writes the full ref into the claim tag message on the forge (commit 28b408e928, 2026-11-24). medici-finance/assay is public, and 3 claim tag messages on the forge carry the field today; I did not read or print their values. That puts the ref in clear on a non-private surface, against the visibility rule at lines 115-121. No Verify row covers it. Tracked by medici-finance/assay#7746.
- Production entropy is still `dispatchEntropy io.Reader = rand.Reader`, now at tools/desk/cmd/deskdispatch/dispatch.go:216 (was :204).

Observed against Expect (Date and Runner for every row are the cells in the two tables above: 2026-11-25, assay-verifier-app[bot] @ b03d8dace34d):
- Row 1: Expect exit 0. Observed pass exit=0; all three package trees passed and the five anchored PASS lines counted 5.
- Rows 2-6: Expect exit 0 plus each row's named behaviour (the refusal set; one `dispatched` line and zero on `--dry-run`; the worktree ref with two different same-second refs and attempt_local 1 then 2; the `released` record cases; a record failure that never fails the dispatch on the non-handoff path). Observed: each pass exit=0, and each row's own `grep -F` for its PASS line matched.
- Row 7: Expect exit 0. Observed pass exit=0; both anchored PASS lines (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree) found.
- Row 8: Expect exit 0 with every consumers routing corroborated. Observed pass exit=0; the command's own assertion (0 disproved, at least 5 corroborated) held for the delivery commit that added deskkit dispatchrecord.go.
- Row 9: Expect exit 0, jq printing `true`, and the claim show naming the same key as a live claim. Observed: fail exit=2, output sha256:b6cb8e120cd7.
  - Disposition: could-not-run (environment), not FAIL. An admitted host row under v1.0.94 runs with an empty HOME, so the second stage cannot open the record store under HOME and `jq` exits 2.
  - No-credit probe, 02:00:50Z, same host and declared Git environment, HOME pointed at a new empty directory: `git config --get assay.dispatchRef` returns a non-empty ref for claim key `assay--desk-supervision--28` (value withheld under the visibility rule), and the `jq` stage exits 2 with "Could not open file ... dispatch-records.jsonl: No such file or directory". That reproduces the witness exit.
  - No-credit probe with the operator HOME, stages 1-5 only, no forge call: exactly one `dispatched` line matches this home's ref, with claim_key `assay--desk-supervision--28`, repo `medici-finance/assay`, kit `verifier`, brief `assay:assay:desk-supervision:28`, tier `strong`, brief_exec_tier `strong`, brief_effort `M`, model_stamp `applied`, attempt_local 21. The `jq -e` stage prints `true` with exit 0. The store file mode reads `-rw-------`.
  - The last stage (`deskclaim-ref show`, a forge claim read) was not exercised. It needs a forge credential, and Verify rows never carry one (medici-finance/assay#4691).

Fail-first: not owed. The frontmatter risk answers are all no, and no row carries a risk-bearing, live, mutating or end-to-end tag.

Attempts:
- Attempt 1, 2026-11-25T01:51:13Z to 2026-11-25T02:00:41Z: the container bracket for rows 1-8, then the host run of row 9. Uncredited (credit-unchecked). A host `--rows 9` call with `--witness` was refused before any row ran (that flag needs the container sandbox); it is not an attempt.

Risk-bearing value: the frontmatter risk answers are all no, but the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger. Enumerated literals (deskkit dispatchrecord.go unless named):
- `dispatchRecordMaxBytes = 256` (:74); `dispatchRefNonceBytes = 6` (:77); `dispatchRefTimeLayout = "20060102T150405Z"` (:80)
- claimKeyRe bound `{1,226}` (:85); dispatchRefSuffixRe nonce width `{12}` (:88)
- identifier bounds in recordRepoRe, recordItemRe, recordBranchRe, recordBriefV1Re, recordBriefV2Re, recordSessionRe (:103-:108)
- effort set S/M/L (:296); directory mode `0o700` (:359); file mode `0o600` (:378); scanner maximum line `1024*1024` (:404, :442)
- dispatchinstructions.go: dispatchInstructionsDigestRe `{64}` (:30)
- `dispatchEntropy io.Reader = rand.Reader` @ tools/desk/cmd/deskdispatch/dispatch.go:216

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes is 48 bits, hex-encoded to the 12 lowercase characters that dispatchRefSuffixRe's `{12}` at :88 and the brief's grammar require; MintDispatchRef reads them with io.ReadFull (:163) from crypto/rand in production (dispatch.go:216), so a collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce), so every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the key's byte class excludes "@" (0x40) and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires for a store that holds the ref in clear; the live store reads `-rw-------`.

Ranked last, reversible, not derived: the directory mode at :359, the scanner line cap at :404 and :442, the identifier bounds at :103-:108 (they follow the brief's grammar), the time layout at :80 (the brief's literal ISO-8601 basic form), and the `{64}` digest width (the hex width of a SHA-256 digest).

**VERIFY: BLOCKED** — 8/9 rows pass: rows 1-8 in the network-off container bracket. Row 9 could not run: an admitted host row has an empty HOME, so the record store is unreadable and `jq` exits 2; past that, its last stage needs a forge credential that rows never carry. I observed no failed obligation. Clearing it takes one of two acts. First, the row 9 re-authoring tracked at medici-finance/assay#4691: reclassify the row or drop its live-state read, a Verify-row amendment the driver makes. Second, the same change as a desk-authored amendment for the driver to merge, tracked at medici-finance/assay#5226. medici-finance/assay#7103 (desk-tools queue: give admitted host rows a read-only roster) does not clear row 9 by itself, because it carries neither the record store nor a forge credential.

### Non-implementer verifier re-run: 2026-11-25, verify-desk verifier App (claude-opus-5-5 verifier), merged main 2fcfb752bbb895773fdd53ecedb2b6eaa8c0ed8b

Row 9 (gate:model) ran first, on the host, as `--rows 9`. The table below is the witness verifyrun appended:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=2 | sha256:3833d33a8251 | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7774 run=9ab82a2ad6370368e84c31df07e66e4d7b14b884d5ecaccb49b0df49bf66a806 source=2fcfb752bbb895773fdd53ecedb2b6eaa8c0ed8b brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Rows 1-8 (check:ci) ran last, in one network-off container bracket with `--rows 1,2,3,4,5,6,7,8`. The closed witness, as the bracket wrote it:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:72a4ec93a5ba | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:da4ad2adc91d | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:237482445247 | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:72159daa9a10 | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 2fcfb752bbb8 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:e5d79f327d3d945ade48259ad69a57e0f22351eb4a1344ae1ae852ba341aa0f5
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7774 run=9ab82a2ad6370368e84c31df07e66e4d7b14b884d5ecaccb49b0df49bf66a806 source=2fcfb752bbb895773fdd53ecedb2b6eaa8c0ed8b brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=9ab82a2ad6370368e84c31df07e66e4d7b14b884d5ecaccb49b0df49bf66a806 source=2fcfb752bbb895773fdd53ecedb2b6eaa8c0ed8b tree=sha256:e5d79f327d3d945ade48259ad69a57e0f22351eb4a1344ae1ae852ba341aa0f5 witness=sha256:4fc8094eec46571289b515070f55154b56186681f8dd60111e1a240a82182d49 opened=2026-11-25T13:04:35Z closed=2026-11-25T13:08:49Z before=receipt after=check-verifier

Run context. Window 2026-11-25T13:03Z to 13:09Z, desk-tools and statusgen v1.0.94, darwin arm64 host. Delivering change: medici-finance/assay#2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 2fcfb752b. Pre-work admission: `deskdispatch --check-verifier` exited 0 for this home and brief before any row (source 2fcfb752bbb8, model claude-opus-5-5, tier strong, attestation issue medici-finance/assay#7774; the attestation run value appears only in the tool-written lines above), and again after this Evidence edit. Order: row 9 on the host first (13:03:55Z to 13:03:58Z), then the container bracket for rows 1-8 last.

Container lane for rows 1-8:
- Image: verify-runner v1.0.94 by index digest sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a, digest-only reference, native linux/arm64, no platform override.
- Sandbox: the flags the open step printed (`--network none`, a `--read-only` root, a fresh module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`, the roster copy read-only at /run/assay-roster/roster.env), plus all capabilities dropped, no-new-privileges, `KUBECONFIG=/dev/null` and the declared verifier Git environment. Rows ran as the host's non-root uid with mounted passwd and group entries.
- Mounts: the home read-only at its own path as the work directory; the repository's git dir read-only at its own path; the receipt read-only; a tmpfs /tmp holding HOME, TMPDIR and GOCACHE; only the witness directory writable. No credential directory was mounted.
- Bracket: opened 13:04:35Z, container 13:04:40Z to 13:08:34Z, closed 13:08:49Z, all from the home as working directory. `--bracket-digest` reads `verdict=match` (`span-lines=tree-digest:1,container-image:1,attestation:1`) on the scratch witness. With `--credit --source 2fcfb752bbb895773fdd53ecedb2b6eaa8c0ed8b` it reads `credit=could-not-check` (the scratch witness is not inside a work tree); that is a pre-landing reading. On the landed brief, the same `--credit` read reports `credit=credited` for this bracket (`bracket=L1227`). The home's only change before the open step was this Evidence section (the heading and the row 9 witness); nothing changed between open and close.
- `statusgen verifyrun --check` on this brief: 8 pass, 1 fail, 0 could-not-run/missing, of 9 Verify rows.

What changed since the last landed run (b03d8dace, earlier on 2026-11-25): no file in the record path changed. The span touches tools/desk only in cellctl tests and the deskdispatch review-lane prompt, mutations and test, plus statusgen heldscope. deskkit dispatchrecord.go, deskdispatch dispatch.go and dispatchrecord.go, and deskclaim-ref claim.go are byte-identical, so every literal line number below is unchanged (re-read at 2fcfb752b). The two earlier observations still stand at the same lines and still change no row result: the brief-to-PR handoff path (tools/desk/cmd/deskdispatch/dispatch.go:727-738 and :534-535) fails a dispatch on a record, run-key or dispatchRef write failure or an empty mint, against Task 3, tracked by medici-finance/assay#7654; and deskclaim-ref claim.go withReviewRun (:160, called at :231, :312 and :394) writes the full ref into forge claim tag messages, against the visibility rule, tracked by medici-finance/assay#7746.

Observed against Expect (Date and Runner for every row are the cells in the two tables above: 2026-11-25, the tool-stamped runner @ 2fcfb752bbb8):
- Row 1: Expect exit 0. Observed pass exit=0; all three package trees passed and the five anchored PASS lines counted 5.
- Rows 2-6: Expect exit 0 plus each row's named behaviour (the refusal set; one `dispatched` line and zero on `--dry-run`; the worktree ref with two different same-second refs and attempt_local 1 then 2; the `released` record cases; a record failure that never fails the dispatch on the non-handoff path). Observed: each pass exit=0, and each row's own `grep -F` for its PASS line matched.
- Row 7: Expect exit 0. Observed pass exit=0; both anchored PASS lines (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree) found.
- Row 8: Expect exit 0 with every consumers routing corroborated. Observed pass exit=0; the command's own assertion (0 disproved, at least 5 corroborated) held for the delivery commit that added deskkit dispatchrecord.go.
- Row 9: Expect exit 0, jq printing `true`, and the claim show naming the same key as a live claim. Observed: fail exit=2, output sha256:3833d33a8251. Graded fail under rule 37: the row ran and its exit contradicted Expect.
  - Cause: the row's definition, not an observed defect in the delivered code. An admitted host row runs with an empty HOME, so the second stage cannot open the record store under HOME and `jq` exits 2. Past that, the last stage (`deskclaim-ref show`, a forge claim read) needs a forge credential that Verify rows never carry. Tracked by the open check-definition issue medici-finance/assay#4691 (row 9 needs a forge credential rows never carry); the re-authoring is also tracked at medici-finance/assay#5226. medici-finance/assay#7103 (read-only roster for admitted host rows) does not clear it, since it carries neither the record store nor a forge credential.
  - Supplemental no-credit probe A, 13:04:17Z, same host and declared Git environment, HOME pointed at a new empty directory: `git config --get assay.dispatchRef` returns a non-empty ref for claim key `assay--desk-supervision--28` (value withheld under the visibility rule), and the `jq` stage exits 2 with "Could not open file ... dispatch-records.jsonl: No such file or directory". That reproduces the witness exit. No acceptance credit.
  - Supplemental no-credit probe B, 13:04:17Z, operator HOME, stages 1-5 only, no forge call: exactly one `dispatched` line matches this home's ref, with claim_key `assay--desk-supervision--28`, repo `medici-finance/assay`, kit `verifier`, brief `assay:assay:desk-supervision:28`, tier `strong`, brief_exec_tier `strong`, brief_effort `M`, model_stamp `applied`, attempt_local 22. The `jq -e` stage prints `true` with exit 0. The store file mode reads `-rw-------`. Stage 6 (the forge claim read) was not exercised. No acceptance credit.

Fail-first: not owed. The frontmatter risk answers are all no, and no row carries a risk-bearing, live, mutating or end-to-end tag.

Attempts:
- Attempt 1, 2026-11-25T13:03:55Z to 2026-11-25T13:03:58Z: the host run of row 9 (1 row). Uncredited (credit-unchecked).
- Attempt 2, 2026-11-25T13:04:23Z to 2026-11-25T13:08:49Z: the container bracket for rows 1-8 (8 rows). Credited at landing: on the landed brief, `--bracket-digest --credit --source 2fcfb752bbb895773fdd53ecedb2b6eaa8c0ed8b` reads `credit=credited` for bracket L1227. The pre-landing read on the scratch witness was could-not-check.

Risk-bearing value: the frontmatter risk answers are all no, but the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger. Enumerated literals (deskkit dispatchrecord.go unless named), re-read at 2fcfb752b:
- `dispatchRecordMaxBytes = 256` (:74); `dispatchRefNonceBytes = 6` (:77); `dispatchRefTimeLayout = "20060102T150405Z"` (:80)
- claimKeyRe bound `{1,226}` (:85); dispatchRefSuffixRe nonce width `{12}` (:88)
- identifier bounds in recordRepoRe, recordItemRe, recordBranchRe, recordBriefV1Re, recordBriefV2Re, recordSessionRe (:103-:108)
- effort set S/M/L (:296); directory mode `0o700` (:359); file mode `0o600` (:378); scanner maximum line `1024*1024` (:404, :442)
- dispatchinstructions.go: dispatchInstructionsDigestRe `{64}` (:30)
- `dispatchEntropy io.Reader = rand.Reader` @ tools/desk/cmd/deskdispatch/dispatch.go:216

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes is 48 bits, hex-encoded to the 12 lowercase characters that dispatchRefSuffixRe's `{12}` at :88 and the brief's grammar require; MintDispatchRef reads them with io.ReadFull (:163) from crypto/rand in production (dispatch.go:216), so a collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce), so every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the key's byte class excludes "@" (0x40) and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires for a store that holds the ref in clear; the live store reads `-rw-------`.

Ranked last, reversible, not derived: the directory mode at :359, the scanner line cap at :404 and :442, the identifier bounds at :103-:108 (they follow the brief's grammar), the time layout at :80 (the brief's literal ISO-8601 basic form), and the `{64}` digest width (the hex width of a SHA-256 digest).

**VERIFY: FAIL** — 8/9 rows pass: rows 1-8 in the network-off container bracket. Row 9 ran and failed (exit=2): an admitted host row has an empty HOME, so the record store is unreadable and `jq` exits 2, and its last stage needs a forge credential that rows never carry. The cause is the row's definition, tracked by the open issue medici-finance/assay#4691 (re-authoring also tracked at medici-finance/assay#5226); supplemental probes show stages 1-5 hold under the operator HOME, with no acceptance credit.
### Non-implementer verifier re-run: 2026-12-02, verify-desk verifier App (claude-opus-5-5 verifier), merged main 5fd7d6574dba5ad9d914ee8cc3dea4cb290e0a6c

Rows 8 and 9 ran first, on the host, as `--rows 8,9 --dry-run`. Row 8 is check:ci and could not run on a darwin host; it ran again in the container bracket below, which supersedes this host row 8. The table below is the witness verifyrun printed:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (on-behalf-of human:ian) (forge-identity) |
| 9 | `R0=$(git config --get assay.dispatchRef) && L=$(jq -c -R --arg r "$R0" 'fromjson? \| select(.event == "dispatched" and .dispatch_ref == $r)' "$HOME/.config/assay/dispatch-records.jsonl") && test "$(printf '%s\n' "$L" \| grep -c .)" -eq 1 && K=$(printf '%s' "$L" \| jq -r .claim_key) && R=$(printf '%s' "$L" \| jq -r .repo) && printf '%s' "$L" \| jq -e --arg k "$K" '.event == "dispatched" and (.dispatch_ref \| startswith($k + "@"))' && deskclaim-ref show "$K" --repo "$R"` | fail exit=2 | sha256:e6d79709ee53 | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8089 run=a08f4ec95080e4713f8872f077e9d14138a783e6da12ca4e52381cf14dae9619 source=5fd7d6574dba5ad9d914ee8cc3dea4cb290e0a6c brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong

Rows 1-8 (check:ci) ran last, in one network-off container bracket with `--rows 1,2,3,4,5,6,7,8`. The closed witness, as the bracket wrote it:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test -count=1 -timeout 1200s -v ./cmd/deskdispatch/... ./cmd/deskclaim-ref/... ./internal/deskkit/... > "${TMPDIR:-/tmp}/b28-all.out" 2>&1 && test "$(grep -c -e '^--- PASS: TestDispatchRecord_Refusals ' -e '^--- PASS: TestDispatchRecordWrittenAtModelStamp ' -e '^--- PASS: TestDispatchRefRecordedInWorktree ' -e '^--- PASS: TestReleaseWritesReleasedRecord ' -e '^--- PASS: TestDispatchRecordFailureNeverFailsDispatch ' "${TMPDIR:-/tmp}/b28-all.out")" -eq 5` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestDispatchRecord_Refusals$' -v > "${TMPDIR:-/tmp}/b28-refusals.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecord_Refusals' "${TMPDIR:-/tmp}/b28-refusals.out"` | pass exit=0 sandbox=container-netns | sha256:67af7983c330 | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordWrittenAtModelStamp$' -v > "${TMPDIR:-/tmp}/b28-write.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordWrittenAtModelStamp' "${TMPDIR:-/tmp}/b28-write.out"` | pass exit=0 sandbox=container-netns | sha256:73dadf67411a | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v > "${TMPDIR:-/tmp}/b28-wt.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRefRecordedInWorktree' "${TMPDIR:-/tmp}/b28-wt.out"` | pass exit=0 sandbox=container-netns | sha256:b55ca5b3c88d | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskclaim-ref/ -run '^TestReleaseWritesReleasedRecord$' -v > "${TMPDIR:-/tmp}/b28-rel.out" 2>&1 && grep -F -e '--- PASS: TestReleaseWritesReleasedRecord' "${TMPDIR:-/tmp}/b28-rel.out"` | pass exit=0 sandbox=container-netns | sha256:f124d38015cc | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskdispatch/ -run '^TestDispatchRecordFailureNeverFailsDispatch$' -v > "${TMPDIR:-/tmp}/b28-nonfatal.out" 2>&1 && grep -F -e '--- PASS: TestDispatchRecordFailureNeverFailsDispatch' "${TMPDIR:-/tmp}/b28-nonfatal.out"` | pass exit=0 sandbox=container-netns | sha256:02c90123cccd | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRecordsRunKey$' -v > "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && go test -count=1 -timeout 300s ./cmd/deskdispatch/ -run '^TestDispatchRefRecordedInWorktree$' -v >> "${TMPDIR:-/tmp}/b28-runkey.out" 2>&1 && grep -e '^--- PASS: TestDispatchRecordsRunKey ' "${TMPDIR:-/tmp}/b28-runkey.out" && grep -e '^--- PASS: TestDispatchRefRecordedInWorktree ' "${TMPDIR:-/tmp}/b28-runkey.out"` | pass exit=0 sandbox=container-netns | sha256:624ab1081287 | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `D=$(git log -1 --diff-filter=A --format=%H HEAD -- tools/desk/internal/deskkit/dispatchrecord.go) && test -n "$D" && statusgen --consumers --root . --brief desk-supervision/28 --delivery "$D" --base "$(git rev-parse "$D^")" > "${TMPDIR:-/tmp}/b28-cons.out" 2>&1 && test "$(sed -n 's/^summary: \([0-9]*\) corroborated, 0 disproved.*/\1/p' "${TMPDIR:-/tmp}/b28-cons.out")" -ge 5` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-02 | assay-verifier-app[bot] @ 5fd7d6574dba (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:b29a927ed4cc2d27b31d08c89a75122a4e1dbec93cbf813e82d17e4ff0086c05
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8089 run=a08f4ec95080e4713f8872f077e9d14138a783e6da12ca4e52381cf14dae9619 source=5fd7d6574dba5ad9d914ee8cc3dea4cb290e0a6c brief=docs/streams/desk-supervision/brief-28-dispatch-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a08f4ec95080e4713f8872f077e9d14138a783e6da12ca4e52381cf14dae9619 source=5fd7d6574dba5ad9d914ee8cc3dea4cb290e0a6c tree=sha256:b29a927ed4cc2d27b31d08c89a75122a4e1dbec93cbf813e82d17e4ff0086c05 witness=sha256:aa0d4049f40536874fe547297cbb8ca1d2b405884e98a2a817ede750940f1459 opened=2026-12-02T18:59:28Z closed=2026-12-02T19:08:19Z before=receipt after=check-verifier

Run context. Window 2026-12-02T18:55Z to 19:17Z, desk-tools and statusgen v1.0.97, darwin arm64 host. Delivering change: medici-finance/assay#2427, squash commit 8164deac5a712b5209d8434ac3007857a001bd0b, an ancestor of 5fd7d6574. Pre-work admission: `deskdispatch --check-verifier` exited 0 for this home and brief before any row (source 5fd7d6574dba, model claude-opus-5-5, tier strong, attestation issue medici-finance/assay#8089; the attestation run value appears only in the tool-written lines above). It exited 0 again after the bracket closed, with the same brief and home digests. Order: rows 8 and 9 on the host first (18:55:58Z to 18:56:18Z), then the container bracket for rows 1-8.

Container lane for rows 1-8:
- Image: verify-runner v1.0.97 by index digest sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e, digest-only reference, native linux/arm64, no platform override.
- Sandbox: the flags the open step printed (`--network none`, a `--read-only` root, a fresh module cache read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`, the roster copy read-only at /run/assay-roster/roster.env), plus all capabilities dropped, no-new-privileges, `KUBECONFIG=/dev/null` and the declared verifier Git environment. Rows ran as the host's non-root uid with mounted passwd and group entries.
- Mounts: the home read-only at its own path as the work directory; the repository's git dir read-only at its own path; the receipt read-only; a tmpfs /tmp holding HOME, TMPDIR and GOCACHE; only the witness directory writable. No credential directory was mounted.
- Bracket: opened 18:59:28Z, container ended 19:07:46Z, closed 19:08:19Z, all from the home as working directory. `--bracket-digest` reads `verdict=match` (`span-lines=tree-digest:1,container-image:1,attestation:1`) on the scratch witness. With `--credit --source 5fd7d6574dba5ad9d914ee8cc3dea4cb290e0a6c` it reads `credit=could-not-check`, because the scratch witness is not inside a work tree. That is a pre-landing reading. The home was clean at the open step, and nothing changed between open and close.

What changed since the last landed run (2fcfb752b, 2026-11-25):
- In the record path, only deskdispatch dispatch.go changed, by 6dc7d130d3 (medici-finance/assay#7818, for medici-finance/assay#7815). It adds claimRoleForKit, so a verifier dispatch from a verify-desk window claims as the verifier App. It touches only claim-credential role selection.
- deskkit dispatchrecord.go and dispatchinstructions.go, deskdispatch dispatchrecord.go, and deskclaim-ref claim.go are byte-identical. Every literal line number below was re-read at 5fd7d6574 and is unchanged.
- Two earlier observations still stand at the same lines and still change no row result:
  - The brief-to-PR handoff path (tools/desk/cmd/deskdispatch/dispatch.go:727-738 and :534-535) fails a dispatch on a record, run-key or dispatchRef write failure, against Task 3. Tracked by medici-finance/assay#7654 (open).
  - deskclaim-ref claim.go withReviewRun (:160, called at :231, :312 and :394) writes the full ref into forge claim tag messages, against the visibility rule. Tracked by medici-finance/assay#7746 (open).
- New in this span, and the cause of row 1: medici-finance/assay#8006 (squash 26d45c73f3, merged 2026-12-01, for medici-finance/assay#4827) added TestResumeOffersStaleHolder to the deskdispatch package. That test reaches the network (see row 1).

Observed against Expect (Date and Runner for every row are the cells in the two tables above: 2026-12-02, the tool-stamped runner @ 5fd7d6574dba):
- Row 1: Expect exit 0. Observed fail exit=1, sandbox=container-netns, output sha256:e3b0c44298fc (the row writes its output to a file, so the captured stream is empty). Graded fail: the row ran and its exit contradicted Expect.
  - Cause, from a supplemental no-credit diagnostic, 2026-12-02 19:08:35Z to 19:16:43Z, runner assay-verifier-app[bot] @ 5fd7d6574dba (verifier session, container). It ran the same command in the same image, with the same sandbox flags and mounts, and kept the output outside the home.
  - The go test exits 1. deskclaim-ref, deskkit and deskkit/untrustcorpus pass. deskdispatch fails on exactly one test, TestResumeOffersStaleHolder (holderhint_test.go:36, "handoff=false: missing \"claim free: pass\"").
  - In that test, the deskwt holder report reads the holder's dispatch claim with a real git ls-remote to the fixture origin. It prints "claim free: could-not-check (... git ls-remote origin (dispatch claims) — git said: fatal: unable to access 'https://github.com/medici-finance/assay.git/': Could not resolve host: github.com)". The test is not hermetic, so it cannot pass network-off.
  - The same diagnostic, run as only that test with `-count=3` (2026-12-02, ended about 19:17Z, same runner), failed 3 of 3. The failure is deterministic, not a flake.
  - The five anchored PASS lines this row counts (TestDispatchRecord_Refusals, TestDispatchRecordWrittenAtModelStamp, TestDispatchRefRecordedInWorktree, TestReleaseWritesReleasedRecord, TestDispatchRecordFailureNeverFailsDispatch) all appear in that diagnostic output (count 5). The row fails at its go test stage, before its count.
  - The defect is in a test added after this brief's delivery, not in the delivered dispatch-record code. The obligation still failed. It needs a filed bug against the test that medici-finance/assay#8006 added.
- Rows 2-6: Expect exit 0 plus each row's named behaviour: the refusal set; one `dispatched` line and zero on `--dry-run`; the worktree ref with two different same-second refs and attempt_local 1 then 2; the `released` record cases; a record failure that never fails the dispatch on the non-handoff path. Observed: each pass exit=0, and each row's own `grep -F` for its PASS line matched.
- Row 7: Expect exit 0. Observed pass exit=0; both anchored PASS lines (TestDispatchRecordsRunKey, TestDispatchRefRecordedInWorktree) were found.
- Row 8: Expect exit 0 with every consumers routing corroborated. Observed in the container: pass exit=0. The command's own assertion (0 disproved, at least 5 corroborated) held for the delivery commit that added deskkit dispatchrecord.go. The host row 8 above (could-not-run, darwin has no unshare) is superseded by this container row.
- Row 9: Expect exit 0, jq printing `true`, and the claim show naming the same key as a live claim. Observed: fail exit=2, output sha256:e6d79709ee53. Graded fail, as in the last landed run: the row ran and its exit contradicted Expect.
  - Cause: the row's definition, not an observed defect in the delivered code. An admitted host row runs with an empty HOME, so the second stage cannot open the record store under HOME and `jq` exits 2. Past that, the last stage (`deskclaim-ref show`, a forge claim read) needs a forge credential that Verify rows never carry.
  - Tracking: the open check-definition issue medici-finance/assay#4691. The re-authoring is also tracked at medici-finance/assay#5226. medici-finance/assay#7103 (open) does not clear it, since it carries neither the record store nor a forge credential.
  - Supplemental no-credit probe A, 2026-12-02 19:00:03Z, runner assay-verifier-app[bot] @ 5fd7d6574dba (verifier session, host): the row command with the declared Git environment and HOME pointed at a new empty directory. The `jq` stage exits 2 with "Could not open file ... dispatch-records.jsonl: No such file or directory", which reproduces the witness exit.
  - Supplemental no-credit probe B, 2026-12-02 18:56:35Z to 18:56:36Z, runner assay-verifier-app[bot] @ 5fd7d6574dba (verifier session, host): operator HOME, each stage run separately.
    - `git config --get assay.dispatchRef` returns a ref for this home. The value is withheld under the visibility rule.
    - Exactly one `dispatched` line matches it, with claim_key `assay--desk-supervision--28`, repo `medici-finance/assay`, kit `verifier`, brief `assay:assay:desk-supervision:28`, tier `strong`, brief_exec_tier `strong`, brief_effort `M`, model_stamp `applied`, attempt_local 23.
    - `jq -e` prints `true` with exit 0.
    - With no forge credential supplied, `deskclaim-ref show` exits 6 (unverifiable: the forge-ref store cannot be opened).
    - The store file mode reads `-rw-------`.
  - Supplemental no-credit probe C, 2026-12-02 19:00:16Z to 19:00:19Z, runner assay-verifier-app[bot] @ 5fd7d6574dba (verifier session, host): the full row command under the operator HOME, with the verifier App's minted read credential supplied to that one command.
    - It exits 0. `jq -e` prints `true`.
    - `deskclaim-ref show` prints HELD for `assay--desk-supervision--28` (state=claimed, branch=-), owned by this verify session: the same key, as a live claim.
    - This meets the row's Expect only outside the admitted row environment, so it gives no acceptance credit.

Fail-first: not owed. The frontmatter risk answers are all no, and no row carries a risk-bearing, live, mutating or end-to-end tag.

Attempts:
- Attempt 1, 2026-12-02T18:55:58Z to 2026-12-02T18:56:18Z: the host run of rows 8 and 9 (2 rows). Uncredited (credit-unchecked).
- Attempt 2, 2026-12-02T18:58:34Z to 2026-12-02T19:08:20Z: the container bracket for rows 1-8 (8 rows). The pre-landing `--credit` read on the scratch witness was could-not-check, so it is uncredited (credit-unchecked) until the landed read.

Risk-bearing value: the frontmatter risk answers are all no, but the delivering diff touches tools/desk/internal/deskkit/, a security-path trigger. Enumerated literals (deskkit dispatchrecord.go unless named), re-read at 5fd7d6574:
- `dispatchRecordMaxBytes = 256` (:74); `dispatchRefNonceBytes = 6` (:77); `dispatchRefTimeLayout = "20060102T150405Z"` (:80)
- claimKeyRe bound `{1,226}` (:85); dispatchRefSuffixRe nonce width `{12}` (:88)
- identifier bounds in recordRepoRe, recordItemRe, recordBranchRe, recordBriefV1Re, recordBriefV2Re, recordSessionRe (:103-:108)
- effort set S/M/L (:296); directory mode `0o700` (:359); file mode `0o600` (:378); scanner maximum line `1024*1024` (:404, :442)
- dispatchinstructions.go: dispatchInstructionsDigestRe `{64}` (:30)
- `dispatchEntropy io.Reader = rand.Reader` @ tools/desk/cmd/deskdispatch/dispatch.go:216

RISK-VALUE: DERIVED — dispatchRefNonceBytes = 6 @ tools/desk/internal/deskkit/dispatchrecord.go:77 — 6 bytes is 48 bits, hex-encoded to the 12 lowercase characters that dispatchRefSuffixRe's `{12}` at :88 and the brief's grammar require; MintDispatchRef reads them with io.ReadFull (:163) from crypto/rand in production (dispatch.go:216), so a collision needs the same claim key, the same UTC second and the same 48 random bits.
RISK-VALUE: DERIVED — claimKeyRe bound {1,226} @ tools/desk/internal/deskkit/dispatchrecord.go:85 — 226 = 256 − (1 for "@" + 16 for the timestamp + 1 for "." + 12 for the nonce), so every ref minted from an accepted key fits within dispatchRecordMaxBytes = 256 @ tools/desk/internal/deskkit/dispatchrecord.go:74; the key's byte class excludes "@" (0x40) and space, so the key/suffix split is unambiguous.
RISK-VALUE: DERIVED — record file mode 0o600 @ tools/desk/internal/deskkit/dispatchrecord.go:378 — owner-only, matching the audit log, as the brief's visibility rule requires for a store that holds the ref in clear; the live store reads `-rw-------`.

Ranked last, reversible, not derived: the directory mode at :359, the scanner line cap at :404 and :442, the identifier bounds at :103-:108 (they follow the brief's grammar), the time layout at :80 (the brief's literal ISO-8601 basic form), and the `{64}` digest width (the hex width of a SHA-256 digest).

**VERIFY: FAIL** — 7/9 rows pass: rows 2-8 in the network-off container bracket. Row 1 failed (exit=1). Its go test run includes TestResumeOffersStaleHolder, added by medici-finance/assay#8006 after this brief's delivery, which does a real git ls-remote and fails 3 of 3 network-off; the five dispatch-record tests the row counts all pass. Row 9 ran and failed (exit=2) on its definition: an empty admitted HOME and no forge credential, tracked by medici-finance/assay#4691 and medici-finance/assay#5226. Supplemental probes show the full row meets Expect under the operator HOME with a verifier read credential; they give no acceptance credit.

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
