---
brief: assay:assay:derived-board:07
title: this repo's rollout — brief-v2 migration, scheduled reconcile, historical backfill as a drift-report PR; --backfill kept for the reconcile verb
why: >-
  Every repository that carries stream boards had phantom rows. The cut is worthless
  until a repo runs the migration, gets the reconcile step, and has its history derived
  once — with the disagreements between what the table said and what GitHub says put in
  front of a human, not silently overwritten. This brief delivers that for this repo;
  each consumer repo runs the same sequence under its own board.
wave: 4
depends: ["derived-board/05", "derived-board/06"]
unblocks: []
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
delivery:
  - {in: "assay#735", covers: partial, note: "statusgen fixes that unblock this repo's brief-v2 migration only; the rollout to other consumers, overlay re-stage and fallback retirement (Task 2-4) remain owed"}
  - {in: "assay#736", covers: partial, note: "brief-v2 migration in this repo only; the rollout to other consumers, overlay re-stage and fallback retirement (Task 2-4) remain owed"}
  - {in: "assay#945", covers: partial, note: "backfill capability and this repo's drift report only; Task 2-4 remain owed"}
  - {in: "assay#1010", covers: partial, note: "the reconcile --apply write arm only; Task 2-4 remain owed"}
  - {in: "assay#1194", covers: partial, note: "this repo's rollout slice and trailer join repair only; its scope keeps the brief in progress, with Task 2-4 still owed"}
  - {in: "assay#5037", covers: partial, note: "retires the stale staged reconcile patch and records this repo's rollout evidence only; Task 2-4 remain owed"}
schema: brief-v2
authored: 2026-08-22 by derived-board scoping session
sources:
  - "docs/streams/derived-board/spec.md §7 (backfill as a drift-report PR)"
  - "migrations/0001-v0.13.0-to-v1.0.0-derived-board.md (brief 06) — the exact workflow YAML adopters add"
  - "freshness-checked 2026-08-22 @ f78ea24 — five stream-bearing repos, resolved via docs/streams/graph-repos.yaml"
exec-tier: any
domain: complicated
consumers:
  - "each consumer repo's .assay-versions, regen workflow and brief migration: out-of-scope (each consumer repo tracks its own rollout on its own board; re-scoped in version 2)"
  - "tools/desk/cmd/deskreconcile/reconcile.go: out-of-scope (called `statusgen reconcile --backfill --apply` when this was written; it now calls `reconcile --apply` without the flag, which statusgen still accepts, Task 4)"
version: 3
id: 3535fcb8-1d38-4a68-b59d-202985f32264
files:
    - .assay-versions
    - docs/brief-rules.md
    - docs/brief-template.md
checks:
  - id: "1"
    class: ci
    run: ls docs/streams/board-drift-*.md | wc -l
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: a number ≥ 1 (this repo's committed drift reports)
  - id: "2"
    class: host
    run: (cd statusgen && GOWORK=off go run . regen --check-generated --root ..)
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: The option --check-generated is gone; the check has to be written for regen --dry-run.
    text: and a positive number of checked stream boards with zero ungenerated or unmarked. A failed or empty scan exits nonzero.
  - id: "3"
    class: ci
    run: grep -c '^  schedule:' .github/workflows/assay-statusgen.yml
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: (the board workflow carries the scheduled reconcile trigger)
  - id: "4"
    class: ci
    run: cd statusgen && GOWORK=off go test ./wiring -run '^TestReconcileJobStatusgenArgs$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReconcileJobStatusgenArgs \('}
    text: named PASS (the scheduled job's run blocks, extracted from the workflow, call `reconcile --apply` with no `--backfill`)
  - id: "5"
    class: ci
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) && mkdir -p "$d/h/.config/assay" "$d/r/docs/streams/dp" "$d/r/src" && (umask 077; printf '%s\n' ASSAY_TRUSTED_LOGINS=example-owner:1 ASSAY_HUMAN_LOGIN_MAP=example-owner:ada > "$d/h/.config/assay/roster.env") && cd "$d/r" || exit 1
      export HOME="$d/h" GIT_CONFIG_NOSYSTEM=1; t=docs/streams/dp/README.md
      g() { git -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false "$@"; }
      page() { printf '%s\n' --- "brief: dp/$1" 'schema: brief-v1' "title: Made up $1" 'wave: 0' 'effort: S' 'gate: model' 'risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}' 'issues: []' 'unblocks: []' 'depends: []' 'outcome: none' 'authored: 2026-09-01 by somebody' 'sources: ["made up"]' --- '' "# Brief $1 (made up)" '' '## Verify' '' '| # | Command | Expect |' '|---|---|---|' "| 1 | \`test -f src/$1.txt\` | exit 0 |" > "docs/streams/dp/brief-$1-x.md"; }
      row() { echo "| $1 | [Made up $1](./brief-$1-x.md) | 0 | S | $2 | $3 | $4 |"; }
      { printf '%s\n' --- 'stream: dp' 'status: active' 'priority: P1' 'track: platform' --- '' '# Made-up stream' '' '## Briefs' '' '| # | Brief | Wave | Effort | Status | Verified | Reviewed |' '|---|---|---|---|---|---|---|'
      row 01 todo — —; row 02 verified '2026-09-17 a-verifier' —; row 03 'done' '2026-09-17 a-verifier' '2026-09-18 a-reviewer'; row 04 todo — '2026-09-18 human:ada'; } > "$t"
      for n in 01 02 03 04; do page $n; done; g init -q . && g add -A && g commit -qm base || exit 1
      for n in 01 02 03 04; do echo "$n" > "src/$n.txt"; g add -A && g commit -qm "work on $n (#${n#0})

      Brief: dp/$n" || exit 1; done
      "$d/sg" reconcile --apply --root . > "$d/out" 2>&1; echo "reconcile: rc=$?"; cat "$d/out"; git diff -U0 -- "$t" | grep -E '^[-+]\|'; echo "changed lines of the table: $(git diff -U0 -- "$t" | grep -c -E '^[-+]\|')"; g status --porcelain
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'reconcile: rc=0'}
      - {kind: lines, op: contains, value: '-| 01 | [Made up 01](./brief-01-x.md) | 0 | S | todo | — | — |'}
      - {kind: lines, op: contains, value: '+| 01 | [Made up 01](./brief-01-x.md) | 0 | S | implemented | — | — |'}
      - {kind: lines, op: contains, value: '+| 04 | [Made up 04](./brief-04-x.md) | 0 | S | implemented | — | 2026-09-18 human:ada |'}
      - {kind: lines, op: contains, value: 'changed lines of the table: 4'}
      - {kind: stdout, op: regex, value: '(?m)^ M docs/streams/dp/README\.md\n?\z'}
    text: 'On a small made-up stream in which each of four briefs has a landed change that names it, `reconcile --apply` gives the three cases: (a) a `todo` row becomes `implemented`; (b) the `verified` and the `done` row are left byte for byte as they were, although a new delivery names them too; (c) in a row that carries a `human:<name>` stamp in Reviewed only the Status cell changes and the stamp stays word for word. No other line of the table and no other file is touched.'
  - id: "6"
    class: ci
    tags: [flow]
    run: n=$(grep -c '"reconcile", "--apply", "--root", ".", "--json", "--repo", repo}' tools/desk/cmd/deskreconcile/reconcile.go); echo "calls=$n backfill=$(grep -v -E '^[[:space:]]*//' tools/desk/cmd/deskreconcile/reconcile.go | grep -c -e --backfill)"; cd statusgen && GOWORK=off go test ./cli -run '^TestLife$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: calls=1 backfill=0}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestLife \('}
    text: 'Both sides of the flag contract (Task 4): the reconcile verb of the desk tools calls `reconcile --apply --json --repo` and no longer passes `--backfill`; statusgen still accepts `--backfill` from an older desk tool and answers `--apply --json` in the form the verb reads'
  - id: "7"
    class: ci
    run: go -C tools/desk test ./cmd/deskreconcile/ -count=1 -timeout 300s
    expect:
      - {kind: stdout, op: contains, value: ok}
    text: (the reconcile verb that depends on the kept flag)
  - id: "8"
    class: ci
    run: git ls-files '*reconcile.patch' | wc -l
    expect:
      - {kind: stdout, op: ==, value: "0"}
    text: (the stale staged reconcile patch stays retired)
  - id: "9"
    class: host
    tags: [dereference]
    run: for n in 735 736 945 1010 1194 5037; do gh pr view $n -R medici-finance/assay --json state --jq .state; done | sort | uniq -c
    expect:
      - {kind: stdout, op: contains, value: 6 MERGED}
    needs: [forge]
    text: (every PR that Task 1 and `delivery:` cite resolves to a merged PR)
  - id: "10"
    class: host
    run: statusgen --consumers --brief derived-board/07
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (after the merge it pins itself to the delivery the single `Brief:` trailer commit names); 0 disproved; the two out-of-scope entries stay UNCHECKED and reviewer-owned
  - id: "11"
    class: host
    tags: [dereference]
    run: gh run list -R medici-finance/assay -w assay-statusgen.yml -e schedule -L 1 --json conclusion --jq '.[0].conclusion'
    expect:
      - {kind: stdout, op: contains, value: success}
    needs: [forge]
    text: '(version 1''s row 6, restored: the most recent scheduled board-workflow run, which carries the reconcile job, concluded success)'
  - id: "12"
    class: ci
    run: |-
      r=$PWD; d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) && mkdir -p "$d/h/.config/assay" "$d/r/docs/streams/dp" && (umask 077; printf '%s\n' ASSAY_TRUSTED_LOGINS=example-owner:1 ASSAY_HUMAN_LOGIN_MAP=example-owner:ada > "$d/h/.config/assay/roster.env") && cd "$d/r" || exit 1
      h=$HOME; export HOME="$d/h" GIT_CONFIG_NOSYSTEM=1; t=docs/streams/dp/README.md
      g() { git -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false "$@"; }
      page() { printf '%s\n' --- "brief: dp/$1" 'schema: brief-v1' "title: Made up $1" 'wave: 0' 'effort: S' 'gate: model' 'risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}' 'issues: []' 'unblocks: []' 'depends: []' 'outcome: none' 'authored: 2026-09-01 by somebody' 'sources: ["made up"]' --- '' "# Brief $1 (made up)" '' '## Verify' '' '| # | Command | Expect |' '|---|---|---|' "| 1 | \`test -f src/$1.txt\` | exit 0 |" > "docs/streams/dp/brief-$1-x.md"; }
      row() { echo "| $1 | [Made up $1](./brief-$1-x.md) | 0 | S | $2 | $3 | $4 |"; }
      { printf '%s\n' --- 'stream: dp' 'status: active' 'priority: P1' 'track: platform' --- '' '# Made-up stream' '' '## Briefs' '' '| # | Brief | Wave | Effort | Status | Verified | Reviewed |' '|---|---|---|---|---|---|---|'
      row 01 todo — —; } > "$t"
      page 01; g init -q . && g add -A && g commit -qm base || exit 1
      "$d/sg" reconcile --apply --root . --repo acme/app > "$d/out" 2>&1; echo "unread: rc=$?"; cat "$d/out"; echo "changed: $(git status --porcelain | wc -l | tr -d ' ')"
      sed -i.x 's/| todo | — | — |/| implemented | — | — |/' "$t"
      "$d/sg" --lint --base HEAD > "$d/out" 2>&1; echo "asserted: rc=$?"; cat "$d/out"; echo "asserted: $(tail -n 1 "$d/out")"
      cd "$r/statusgen" && HOME="$h" GOWORK=off go test ./wiring -run '^TestReconcileJobCouldNotCheckFails$' -count=1 -v
    expect:
      - {kind: lines, op: contains, value: 'unread: rc=2'}
      - {kind: lines, op: contains, value: 'changed: 0'}
      - {kind: lines, op: contains, value: 'asserted: rc=0'}
      - {kind: lines, op: contains, value: 'asserted: LINT: PASS'}
      - {kind: stdout, op: regex, value: '(?m)the merged pull requests were not read, so nothing was written'}
      - {kind: stdout, op: regex, value: '(?m)^NOTICE: dp/01 \(implemented\): could-not-check: .*history names no merge that did, and not every merged pull request was read'}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestReconcileJobCouldNotCheckFails \('}
    text: A `reconcile --apply` that could not read the forge exits 2 and writes nothing. A state that somebody typed without a witness is reported as could-not-check with a reason that names the state, also when the pull requests were not read. And the scheduled job fails its tick on such an exit, so a `success` in check 11 is never an offline or unread run
---

# Brief 07 — rollout + backfill

## Context
**Version 3.** Row 2 reads every stream’s board declaration and table markers. Its exit status records discovery or scan failures. The version 2 run below is historical evidence.

**Re-scoped (version 2).** This brief now covers this repo only. Version 1 also carried
the rollout to each consumer repo (old Task 2), a consumer-side overlay re-stage of the
spec docs and desk skills (old Task 3), and retiring the `--backfill` fallback once every
repo had merged (old Task 4). Their dispositions are recorded in the Task list below; the
original rollout description is kept here because it is the sequence each consumer repo
follows under its own board.

As originally written, the files below were touched per consumer repo, one PR each; this
repo first.

files:
- `.assay-versions` — re-pinned to v1.0.0 by `upgrade-assay` (sha256 from the published release's `checksums.txt`, harvested not typed).
- **the repo's statusgen regen workflow** — `reconcile` step + read permissions + schedule, exactly the YAML from the migration's release note.
- `docs/streams/*/README.md`, `docs/streams/*/brief-*.md` — migrated by the migration op.
- **private toolkit only:** `docs/brief-rules.md`, `docs/brief-template.md` — and the four skills: overlay re-stage from the public copies (public is now the newer text).
- **`statusgen reconcile --backfill --root . --repo <owner/name> --report`** — produces `docs/streams/board-drift-<date>.md`: one row per brief where `hand-said ≠ derived`, with the witness (or "no PR carries a trailer; last hand edit <sha>"). Committed in the same PR so the reviewer sees the drift before the generated table replaces the old one.

facts:
- Historical PRs have no trailer. `--backfill` uses a DECLARED, reviewable fallback for
  history only: a merged PR whose branch name or body contains the brief id in the
  `<stream>/<NN>` or `<stream>-<NN>` form. Every backfilled edge is listed in the report
  with its source. The scheduled reconcile job runs trailer-only (no `--backfill`); the
  fallback stays an explicit opt-in flag (see Task 4).
- Rows where hand-said `implemented`/`verified`/`done` and no PR is found are NOT demoted
  silently: they render `unknown (no witness — hand-asserted <state> at <sha>)` until a
  human either links the PR (adds the trailer to the merged PR's body via edit, which the
  next reconcile reads) or accepts the demotion in the drift PR.
- Workflow-file pushes in every repo are the human's; each rollout PR is opened by the
  worker with the workflow change included and the human pushes that file.
- Rate limits: one rollout PR at a time per repo; the reconcile step's single list call
  per run is the budget.

## Ground rules
- NEVER git push workflow files / trigger workflows; open the PR with the change and
  name the workflow file in the body for the human.
- Stop at `implemented` per repo; the board itself proves the rest.
- Never resolve a drift row by editing a table; link or accept, in the report.

## Task
1. **This repo — DONE.** Delivered by the merged PRs the `delivery:` list cites: the
   statusgen fixes that unblocked the migration (#735), the brief-v1 → brief-v2 migration
   (#736), `reconcile --backfill --report` and this repo's drift report (#945), the
   `reconcile --apply` write arm (#1010), the brief-v2/trailer join repair and this
   repo's rollout slice (#1194), and the retirement of the stale staged reconcile patch
   once the scheduled reconcile job was live in the board workflow (#5037). This repo is
   the source of the tooling, so it carries no root `.assay-versions` to re-pin; the
   `upgrade-assay --to v1.0.0` step of the original sequence does not apply here.
2. **Each consumer repo — MOVED OUT.** Each consumer repo's rollout (pin, regen-workflow
   reconcile step, migration, backfill report) belongs to that repo's own board, as its
   own brief and PR. This brief keeps this repo only.
3. **Overlay re-stage — RETIRED, not applicable.** The four desk skills and the brief spec
   docs have one canonical home, in this repo; the consumer-side overlay mirror they would
   have been re-staged into was retired, so there is nothing to re-stage.
4. **`--backfill` fallback — KEPT (recorded decision).** The brief offered two endings:
   remove the historical fallback flag, or leave it refusing. Neither: the flag stays as
   an explicit, declared opt-in, because the desk-side reconcile verb calls
   `statusgen reconcile --backfill --apply` (`tools/desk/cmd/deskreconcile/reconcile.go`,
   the `sgArgs` line in step 3) when this was decided. That verb has since dropped the flag; the
   new statusgen still accepts it, without effect, for desk tools of an older release. The
   default path stays trailer-only: the scheduled reconcile job in the board workflow runs
   without `--backfill`, and its job tests pin that.

## Verify (executable — no prose-only DoD items)
Every row runs from the repository root on `main`.


## Evidence
<!-- appended at implementation time -->

### Implementer run — `--apply` closes the report-only wiring gap — 2026-09-13 implementer, branch off main

**What this run covers.** `reconcile --backfill [--report]` was READ-ONLY: it could derive
a cell and report drift, but nothing wrote the derived value back into a stream README's
Status column — the house's own board-regen job had expected `--backfill` to actually flip
stale rows and found it never does (#945 tracks this brief; the gap itself surfaced from
that rollout work). This run adds `--apply` (`statusgen/reconcileapply.go`,
`statusgen/reconcile.go`): it requires `--backfill`, writes ONLY the witnessed
todo/in-progress → implemented transition (a real `Brief:` trailer or the declared
backfill branch/body match — never the backfill's no-PR hand-said `unknown` shape, never
verified/done), and never touches Verified/Reviewed or any `human:<name>` sign-off stamp.

**Fail-first.** `statusgen/reconcileapply_test.go` was written against the pre-change tree
first: with `reconcileapply.go` removed and `reconcile.go`'s `--apply` wiring reverted, the
suite fails to compile (`undefined: applyReconcileWrites`, `undefined: writeStatusCell`) —
the capability plainly does not exist. Restoring the change turns every case green,
including Verify row 9's three named assertions above.

**Environment.** Own worktree off `refs/remotes/origin/main`; offline, no network reads.
`go test ./... -run 'TestApplyReconcileWrites|TestWriteStatusCell'` (run inside the
`statusgen/` module), `gofmt -l`, and `go vet ./...` all clean. The pre-existing
`reconcile`/`backfill`/`readmetable` suites were re-run bounded and remain green (no
regression).

This is an IMPLEMENTER run, not a verdict — the frontmatter gate is model, and the flip is
the reviewer/verify-gate's per the Review section below.

### Implementer run — this repo's slice (Task 1) — 2026-10-30, branch off main @ 57285f1a9

**What this run covers.** Task 1 only, for this repo. Tasks 2-4 (each consumer repo,
the private toolkit's overlay re-stage, retiring the historical fallback after every repo
merges) are other checkouts and other PRs and remain owed. This repo is the SOURCE of the
tooling, so it carries no root `.assay-versions` to re-pin (the pin files here are adopter
fixtures); its workflow step and its drift reports already existed. What was wrong: the
stream README still described the reconcile step as "staged, not applied" and the staged
`assay-statusgen.reconcile.patch` was still committed, although the hourly `reconcile` job
(trailer-only, read-scoped token, `schedule`) was promoted into
`.github/workflows/assay-statusgen.yml` by a human push. Applying that patch now would add
a second `--backfill` reconcile to the push-time job. This run retires the patch and fixes
the README paragraph. Nothing in the generated Briefs table was hand-edited; this brief's
row is derived from the PRs carrying its `Brief:` trailer. This PR is declared a partial delivery in the `delivery:` list
above, so the row stays in-progress while Tasks 2-4 are owed.

**Verify rows, run offline against the head above.**


**Fail-first.** Not applicable: this diff carries no test, only docs, a changelog fragment and
the removal of a stale patch file; the Verify-9 suite is unchanged and was re-run green.

**Owed to a human.** Rows 5-6 need the forge; rows 1, 7 and Tasks 2-4 need the other
checkouts. The brief therefore keeps its partial `delivery:` entries.

### Re-scope run (version 2) — 2026-11-17, branch off main @ 999315147

**What this run covers.** A re-scope, not new code. Task 1 is recorded done against the
six merged PRs in `delivery:` (each confirmed merged on the forge before this edit); the
consumer rollout moves to each consumer repo's own board; the overlay re-stage is retired
as not applicable; and the `--backfill` decision is recorded as KEEP (Task 4). The Verify
table was rewritten. Version 1's rows 1, 7 and 8 checked a `v1.0.0` pin this repo does not
carry, other checkouts, and a consumer-side copy, none of which this repo's scope delivers;
they are dropped. Rows 2 and 3 carry forward as row 2, row 4 as row 1, and row 9 as row 5.
Version 1's rows 5
and 6 are this repo's own obligations and stay: row 6 (last scheduled board-workflow run
concluded `success`) is restored unchanged as row 11. Row 5 (a full online
`statusgen reconcile --json` in which every `unknown` names a hand-asserted state or a
missing trailer, and none says `offline` in CI) is restored as row 12, a fixture row over
the same two properties, with row 11 supplying the live half: the full history read did
not finish inside a 600-second bound from a workstation (`timeout 600` exit 124, no JSON
emitted), so the literal command is not a row a verifier can complete. The
`delivery:` entries are append-only history and are left as they were; their "Task 2-4
remain owed" notes describe version 1's scope. The two Evidence runs above use version 1's
row numbers (their row 9 is row 5 below).

**Verify rows, run against the head above** (statusgen v1.0.87, offline except where noted;
rows 11 and 12 were added in review and run on 2026-11-18 on this branch after merging main).


## Review
Gate: model. Reviewer records verdict + date via the generated board.
Reviewer question: open the drift report and pick three rows at random — does each
witness link resolve to the PR it claims?
