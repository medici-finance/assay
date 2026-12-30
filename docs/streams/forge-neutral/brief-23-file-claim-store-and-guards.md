---
brief: assay:assay:forge-neutral:23
title: File claim store — claims in a directory on the cell's host, with the single-host declaration and the container, filesystem and mixed-store guards
why: >-
  A cell whose desks are plain processes on one host needs nothing from the forge to arbitrate
  its own dispatches, yet today it must give every dispatching role repository write to do so.
  A directory store removes that need on every forge and tier. It is also exactly the design
  that once double-dispatched when two machines each had their own directory, so it ships only
  together with the guards that turn the unsupported cases into a refusal or a standing
  notice.
wave: 3
depends: ["forge-neutral/21"]
unblocks: ["forge-neutral/24", "forge-neutral/28", "forge-neutral/30"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
issues: [1267]
schema: brief-v2
authored: 2026-09-17 by forge-neutral authoring session (issue 1267)
sources:
  - "#1267 — the problem statement, the driver's direction of 2026-09-17, and the required spec contents"
  - "docs/streams/forge-neutral/reviewer-write-boundary.md — the scoping doc this brief implements; section numbers below refer to it"
  - "the rulings of 2026-09-17 recorded in the spec's §10 — this brief is written on them (C: declaration required, notice every boot; E: rewrite in place under the lock, torn file unverifiable; H: containers never use this store; L: a directory on a network filesystem is a notice on every boot, never a refusal)"
  - "tools/desk/internal/deskkit/claim.go:147-190 and 217-323 — the shipped directory lock and exclusive-create primitive this store reuses"
  - "tools/desk/cmd/deskclaim/main.go:30-35 — why dispatch claims left the machine-local directory on 2026-08-13; the failure the guards exist for"
  - "tools/desk/cmd/deskroster/main.go:1-10 — the roster is machine-local, so the tool cannot observe another host"
  - "freshness-checked 2026-09-17 @ c67cc371 (origin/main)"
exec-tier: strong
exec-tier-why: "question (c): mutual exclusion under concurrency, where a subtle error survives every single-process test"
gate-why: >-
  This brief adds a place to keep dispatch claims that is invisible to any machine not
  sharing it — claim custody. The human confirms the store is refused without the operator's
  single-host declaration and inside a container, that the boot output says the declaration
  is not verified, that live claims on the forge make it refuse during the removal window,
  and that a directory on a network filesystem — identified or undetermined — produces the
  ruled notice on every boot and is never refused on that ground (spec §10 L, ruled).
decision-trigger: start
domain: complicated
consumers:
  - "tools/desk/internal/deskkit/claimstore_file.go: follow-up forge-neutral/23 (this brief; flips to fixed-here when the implementation edits the path)"
  - "tools/desk/internal/deskkit/claimstore.go (resolver preconditions): follow-up forge-neutral/23 (this brief; flips to fixed-here when the implementation edits the path)"
  - "tools/desk/README.md: follow-up forge-neutral/23 (this brief; flips to fixed-here when the implementation edits the path)"
  - "the boot check's store line and notices: follow-up forge-neutral/25"
  - "cell scaffolds that write the keys: follow-up forge-neutral/28"
  - "deletion of the forge-side mixed-store read with the forge store: follow-up forge-neutral/32"
version: 1
id: adab60fb-cc64-4c4f-95bf-11739ca9d449
files:
    - tools/desk/internal/deskkit/claimstore_file.go
    - tools/desk/internal/deskkit/claimstore_file_test.go
    - tools/desk/internal/deskkit/claimstore.go
    - tools/desk/internal/deskkit/mutations.json
    - tools/desk/README.md
checks:
  - id: "1"
    class: host
    run: grep -c -F '**Status:** approved' docs/streams/forge-neutral/reviewer-write-boundary.md
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: the spec this brief implements is approved; `0` means STOP, do not start
  - id: "2"
    class: ci
    run: cd tools/desk && go test ./internal/deskkit/ -run 'TestClaimStoreConformance' -count=1 -timeout 300s -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the `file` backend passes every row the forge store passes, including `show`/`list` byte parity (spec V1)
  - id: "3"
    class: ci
    run: cd tools/desk && go test ./internal/deskkit/ -run 'TestFileStoreRaceExactlyOneAcquires' -count=5 -timeout 300s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: on all five runs (spec V2)
  - id: "4"
    class: ci
    run: cd tools/desk && go test ./internal/deskkit/ -run 'TestFileStoreTornFileIsUnverifiable' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a truncated claim file yields exit 6 on read, acquire and release; never FREE
  - id: "5"
    class: ci
    tags: [mutation]
    run: cd tools/desk && for p in "filestore-plain-create|go test ./internal/deskkit/ -run '^TestFileStoreRaceExactlyOneAcquires$' -count=5" "filestore-torn-reads-as-absent|go test ./internal/deskkit/ -run '^TestFileStoreTornFileIsUnverifiable$' -count=1"; do n=${p%%|*}; t=${p#*|}; f=$(grep -rlF --include='*mutations.json' -e "\"$n\"" .) && m=$(mktemp) && jq -e --arg n "$n" --arg t "$t" '.mutations |= map(select(.name==$n)) | select((.mutations|length)==1) | .test=$t | .control=.mutations[0] | del(.schemata,.select)' "$f" > "$m" && go run ./cmd/muhar -spec "$m" || exit 1; done
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^  CAUGHT +filestore-plain-create$'}
      - {kind: stdout, op: regex, value: '(?m)^  CAUGHT +filestore-torn-reads-as-absent$'}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: excludes, value: NOT_CAUGHT}
      - {kind: stdout, op: excludes, value: COULD_NOT_MUTATE}
      - {kind: stdout, op: regex, value: '(?s)(Totals: 1 caught, 0 NOT CAUGHT, 0 could-not-mutate\..*){2}'}
    text: |-
      the `mutations.json` entries named `filestore-plain-create` and `filestore-torn-reads-as-absent`
      rows 3 and 4 go RED respectively
  - id: "6"
    class: ci
    run: cd tools/desk && go test ./internal/deskkit/ -run 'TestFileStoreRefusedWithoutSingleHostDeclaration' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: refused, exit 6, message names `ASSAY_CLAIM_SINGLE_HOST` (spec V3)
  - id: "7"
    class: ci
    run: cd tools/desk && go test ./internal/deskkit/ -run 'TestFileStoreContainerAndFilesystemGuards' -count=1 -timeout 120s -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'subtests: container detected → refused naming `service`; network filesystem identified → **resolves**, with the every-boot NOTICE naming the filesystem type; filesystem undetermined → resolves, with the every-boot NOTICE saying the type was not determined; in neither filesystem subtest is the exit code 6 (spec V7)'
  - id: "8"
    class: ci
    tags: [risk-bearing]
    run: cd tools/desk && go test ./internal/deskkit/ -run 'TestMixedStoresRefuse' -count=1 -timeout 120s -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'subtests: live forge claim while resolving `file` → refused; live file claim under the legacy resolution → refused; forge read impossible → refused as could-not-check (spec V4)'
  - id: "9"
    class: ci
    tags: [mutation]
    run: cd tools/desk && for p in "filestore-skips-mixed-store-read|go test ./internal/deskkit/ -run '^TestMixedStoresRefuse$' -count=1"; do n=${p%%|*}; t=${p#*|}; f=$(grep -rlF --include='*mutations.json' -e "\"$n\"" .) && m=$(mktemp) && jq -e --arg n "$n" --arg t "$t" '.mutations |= map(select(.name==$n)) | select((.mutations|length)==1) | .test=$t | .control=.mutations[0] | del(.schemata,.select)' "$f" > "$m" && go run ./cmd/muhar -spec "$m" || exit 1; done
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^  CAUGHT +filestore-skips-mixed-store-read$'}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: excludes, value: NOT_CAUGHT}
      - {kind: stdout, op: excludes, value: COULD_NOT_MUTATE}
      - {kind: stdout, op: regex, value: '(?s)(Totals: 1 caught, 0 NOT CAUGHT, 0 could-not-mutate\..*){1}'}
    text: |-
      the `mutations.json` entry named `filestore-skips-mixed-store-read`
      row 8's first subtest goes RED
    unmatched:
      - 'That it is the first subtest that goes red: the tool reports the test, not the subtest.'
  - id: "10"
    class: human
    tags: [flow, dereference]
    target: 'With a config home whose reviewer grant records repository **read**, `ASSAY_CLAIM_STORE=file` and the declaration set: run a review dispatch against a fixture repository, then `deskclaim-ref show fixture--issue-1` and `desksupervise status`'
    text: dispatch reports `store file`; both readers show the holder; no ref was written to the fixture (spec V5)
  - id: "11"
    class: host
    run: (cd statusgen && go build -o /tmp/statusgen-fn23 .) && /tmp/statusgen-fn23 --root . --consumers --brief forge-neutral/23
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "12"
    class: ci
    run: cd tools/desk && go test ./internal/deskkit/ -run 'TestFileStoreNetworkFilesystemStillNeedsDeclaration' -count=1 -timeout 120s -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'with the directory identified as a network filesystem and `ASSAY_CLAIM_SINGLE_HOST` unset: refused, exit 6, message names the declaration; the filesystem NOTICE does not stand in for it. The declaration remains the refusing guard'
  - id: "13"
    class: ci
    tags: [mutation]
    run: cd tools/desk && for p in "filestore-network-fs-notice-dropped|go test ./internal/deskkit/ -run '^TestFileStoreContainerAndFilesystemGuards$' -count=1"; do n=${p%%|*}; t=${p#*|}; f=$(grep -rlF --include='*mutations.json' -e "\"$n\"" .) && m=$(mktemp) && jq -e --arg n "$n" --arg t "$t" '.mutations |= map(select(.name==$n)) | select((.mutations|length)==1) | .test=$t | .control=.mutations[0] | del(.schemata,.select)' "$f" > "$m" && go run ./cmd/muhar -spec "$m" || exit 1; done
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^  CAUGHT +filestore-network-fs-notice-dropped$'}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: excludes, value: NOT_CAUGHT}
      - {kind: stdout, op: excludes, value: COULD_NOT_MUTATE}
      - {kind: stdout, op: regex, value: '(?s)(Totals: 1 caught, 0 NOT CAUGHT, 0 could-not-mutate\..*){1}'}
    text: |-
      the `mutations.json` entry named `filestore-network-fs-notice-dropped`
      row 7's two filesystem subtests go RED — a resolve with no NOTICE is the silent case the ruling did not accept
    unmatched:
      - 'That both filesystem subtests go red: the tool reports the test, not the subtest.'
---

# Brief 23 — File claim store and guards

## Context
files:
- `tools/desk/internal/deskkit/claimstore_file.go` (planned), `tools/desk/internal/deskkit/claimstore_file_test.go` (planned)
- `tools/desk/internal/deskkit/claimstore.go` (planned) — brief 21's resolver file, present once that brief has landed; this brief adds the preconditions for `file` and the mixed-store check.
- `tools/desk/internal/deskkit/mutations.json`; `tools/desk/README.md` — and `changelog/<branch-slug>.md` (planned)

single-point-of-failure: the exclusive create under the directory lock — behind it, the
supervisor's staleness reclaim (elapsed time plus no live branch; a different signal in a
different component) and branch-as-claim once the worker's branch is pushed, which is on the
forge under every store. For the cross-host case the single control is the operator's
declaration, and the layer behind it, during the removal window, is the forge-side mixed-store
read; a second host that also runs a `file` store is NOT detectable (spec T12) — stated, not
hidden. That includes two machines sharing one claims directory over a network mount: by
ruling (spec §10 L) the tool does not refuse it, so the declaration and the every-boot notice
are the only controls there.

facts:
- Shape: the spec's §4.1. One file per claim key under `ASSAY_CLAIM_DIR` (default
  `<config home>/dispatch-claims`); same holder encoding, TTLs, verbs, exit codes and
  `show`/`list` lines as every other store.
- Ruled mechanics (spec §10 E): acquire = exclusive create; advance / steal = compare against
  the content hash last read, then rewrite in place; release = compare-and-delete; all under
  the existing directory lock. A lock that cannot be held, a file that cannot be read, or a
  **torn** file (does not parse as one complete holder record) is exit 6 — never "free".
- Preconditions to resolve `file` (spec §6):
  1. `ASSAY_CLAIM_SINGLE_HOST=yes` (ruled, §10 C);
  2. the process is not running in a container or pod (ruled, §10 H) — detected → refuse naming
     `service`; cannot be determined → the resolver says so in its provenance string;
  3. the directory exists with owner-only permissions and a store marker (cell name, store
     kind) that agrees;
  4. the filesystem guard — **ruled (spec §10 L, 2026-09-17, answer C): a NOTICE, never a
     refusal.** Directory positively identified as a network filesystem → resolve, with a
     NOTICE on every boot naming the filesystem type found and saying the file store is
     supported on local disks only; filesystem type cannot be determined → resolve, with a
     NOTICE on every boot saying the type was not determined and the same "local disks only"
     sentence. This precondition never refuses. Brief 20's S4 result fixes which OSes can
     name the type, and so which of the two wordings an operator sees;
  5. during the removal window only: a forge-side read of both claim namespaces shows no live
     claim for the repo. The read needs read access only; if it cannot be performed the result
     is could-not-check → refuse. Brief 32 deletes this precondition with the forge store.
- Preconditions 1, 2, 3 and 5 refuse; precondition 4 only ever prints. The single-host
  declaration (precondition 1) **remains the refusing guard** for the cross-host case. What
  the ruling on L accepts, stated plainly: a claims directory on a mount shared by two
  machines is stopped by the declaration and the notice only — not by the tool.
- The reverse check, window only: the legacy resolution refuses while the default claims
  directory holds a live claim for the repo.
- Precondition 5 and the reverse check ship in the same release as the `file` backend, never
  after it: since the 2026-10-13 amendment of forge-neutral/21
  (ratified by the maintainer: https://github.com/medici-finance/assay/issues/2753#issuecomment-6147676148), a build that does not ship `file`
  resolves `ASSAY_CLAIM_STORE=file` to the legacy forge-ref store, so during an upgrade an old
  process claims on the forge while an upgraded one claims in the directory. Only these two
  checks see that mix, and they run only in builds that ship `file`; the old process never
  refuses. When the upgraded process claims first, the old one claims on the forge anyway, and
  the mix is detected on an upgraded process's next resolve, after both holders exist: loud,
  not prevented.
- Supported: local disks. The README says so and says everything else is unsupported; a cell
  that cannot meet that uses `service`.

## Human decision
A cell whose desks all run as ordinary programs on one computer can keep its dispatch claims in
a folder on that computer instead of on the code-hosting platform. Then no role needs write
access to the repository just to record a claim. The risk is known from experience: if a second
computer also dispatches the same repository with its own folder, neither sees the other and
the same work is started twice. The tools cannot see other computers. It has been ruled that
the folder is refused unless the operator has declared this is the only computer, that every
start repeats that this is declared and not verified, and that anything running in a container
must use the claim service instead.

**The network-drive question is ruled (2026-09-17; spec §10 L, answer C).** It was asked as:
refuse when the tools can tell the folder is on a network drive and print a notice when they
cannot tell; refuse in both cases; or print a notice only and never refuse. The answer is
**notice only, never refuse**: whenever the folder is on a network drive, or the tools cannot
tell what kind of drive it is on, every start prints a standing notice that the folder store
is supported on local disks only, and the tools carry on. What that accepts: if two computers
share one claims folder over a network drive, nothing in the tools stops them — only the
operator's only-computer declaration, which is still required and still refused when absent,
and the notice. The safety of such a folder remains unmeasured.

What is left to decide is whether the store, built to these rulings, is approved to start.

Options:
1. **Approve as ruled** — declaration required and refused without it; containers refused;
   network drive or unknown drive type is a standing notice, never a refusal.
2. **Hold** — do not start; say what is missing.

Default if no answer: none — blocks until answered.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- **Do not start until `docs/streams/forge-neutral/reviewer-write-boundary.md` reads `**Status:** approved`.** Verify row 1 checks it. A
  `draft` spec means the questions in its §10 are still open; building on a default that is
  later ruled the other way is rework on the identity chain.
- Do not weaken the directory-lock wait or the fail-closed returns in the shipped primitive to make a test faster.

## Task
1. Implement the `file` backend on the shipped lock and exclusive-create primitive; add it to
   the conformance table.
2. Implement the five preconditions and the reverse check in the resolver; each refusal is
   exit 6 before any worktree, naming the key or the evidence found and the remedy (drain,
   then switch — spec §7). Precondition 4 is the exception by ruling: it never refuses; it
   returns the NOTICE text the boot check (brief 25) prints on every boot.
3. Race test: N processes, one key, exactly one acquires, the rest exit 5. Torn-file test.
4. Mutation entries: (a) replace the exclusive create with a plain create; (b) skip the
   forge-side mixed-store read; (c) treat a torn file as absent; (d) drop the filesystem
   NOTICE (`filestore-network-fs-notice-dropped`).
5. README: the store, the keys, "local disks only", the container rule, the drain — and, in
   the spec's words, that a network filesystem is a notice and not a refusal, so a directory
   shared by two machines is stopped by the declaration and the notice only.

## Verify (executable — no prose-only DoD items)

## Pre-mortem → detection map
| Failure mode of the work | Caught by |
|---|---|
| Two dispatchers on one host both acquire | rows 3, 5 |
| A half-written claim file is read as "no claim" | rows 4, 5 |
| A second host with forge-stored claims runs beside a file store during the window | rows 8, 9 |
| A second host with its OWN file store runs beside this one | **no row** — not detectable (spec T12). Recorded review-only: the declaration, the every-boot notice (brief 25) and the adopter docs (brief 29) are the controls, and the spec says so in words |
| The store is started inside a container | row 7 |
| The store is pointed at a network filesystem | **not refused, by ruling** (spec §10 L). Rows 7 and 13 prove the NOTICE is printed on every boot in both cases and cannot be silently dropped; row 12 proves the declaration still refuses. Two machines sharing such a directory are stopped by the declaration and the notice only — accepted residue, stated in the README |
| An implementer "tightens" the filesystem guard back into a refusal | row 7 asserts both filesystem subtests resolve; review |
| Output differs from the other stores and breaks a parser | row 2 |

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

## Review
Gate: **human** (from frontmatter — `sensitive-data: yes`; where claims are kept and who can see them). Reviewer records
verdict + date in the stream README table.

Reviewer questions for an identity-chain brief, answered in the verdict:
1. What single control stands between two hosts and a double dispatch? (The operator's declaration; beneath it, during the window, the forge-side mixed-store read — and nothing for a second file store, nor for one directory shared over a network mount, where by ruling the tool prints a notice and does not refuse. The spec states both.) Is that acceptable?
2. Does any row prove the lower layer with the upper bypassed? (Row 5 removes the atomic create and the torn-file rule; row 9 removes the mixed-store read; row 10 runs with a credential that cannot write to the forge.)
