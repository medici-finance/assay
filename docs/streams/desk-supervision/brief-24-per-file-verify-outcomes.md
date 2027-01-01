---
brief: assay:assay:desk-supervision:24
title: One file per verify outcome — retire the shared appended outcomes log
why: >-
  Every verify Evidence PR appends one line to one shared file, and the forge merges pull requests
  server-side without the `merge=union` driver that file relies on, so each Evidence landing turns
  every sibling Evidence PR CONFLICTING (19 of 40 open on 2026-09-27, the oldest ten days old). Each
  conflict costs a merge of main, a head move past the approval, and a re-review. Writing each
  outcome as its own new file means concurrent Evidence PRs never touch the same path, which ends
  the conflict class, removes the size cap that single file keeps outgrowing, and makes "latest
  outcome per brief" a timestamp read instead of a line-position read. The same writer also starts
  refusing the three receipt defects reviewers keep bouncing Evidence PRs for, so they are fixed once
  at the source instead of once per PR.
wave: 0
depends: []
unblocks: ["desk-supervision/25", "desk-supervision/26"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [882, 1338]
schema: brief-v2
version: 4
id: 7dc7ad21-b2f0-450e-8969-20b007e92331
authored: 2026-09-27 by worker-desk authoring session (#882, the per-file outcomes option)
exec-tier: strong
exec-tier-why: >-
  (b) correctness spans one writer, two reader modules in separate Go modules, a register the board
  generator must skip, a data migration and a transition window where both layouts are live; (c) a
  reader that silently drops or double-counts a record survives a happy-path test.
domain: complicated
sources:
  - "medici-finance/assay#882 — the conflict class: every verify Evidence PR appends to one shared log and goes CONFLICTING when a sibling lands"
  - "https://github.com/medici-finance/assay/issues/882#issuecomment-5857907228 — the driver's acceptance (own login, 2026-09-27) of the plan on #882: briefs desk-supervision/24-26 plus the verify-desk and pr-review-desk skill edits"
  - "option name: this brief carries 'per-file outcomes' (one file per verify outcome); its siblings are 'approval carry' (desk-supervision/25) and 'batched landing' (desk-supervision/26) — three alternatives for the conflict class #882 tracks"
  - "medici-finance/assay#882, comment of 2026-09-27 — recurring verify-wake-v1 receipt defects found in review of #1706-#1713 (inputs omit deliverables, free-text blocker_ref, brief hash that does not match the brief as it lands); the comment asks that the redesign fold writer-side validation into this brief"
  - "medici-finance/assay#1338 — the per-file size cap class on the shared log (raised to 4 MiB, rotation still owed)"
  - "medici-finance/assay#588 — the `merge=union` attribute (landed 2026-09-07 in 7aa97b7db)"
  - "docs/streams/fresh-views/brief-04-shared-append-only-log-discipline-verify-outcomes-jsonl-merge-union-deskevidence-post-write-sha.md — the prior remedy for this class; lineage in facts"
  - "docs/streams/desk-supervision/brief-23-evidence-lander-gatekeeper.md — its scope rules name the appended log; see consumers"
  - "live read 2026-09-27 ~16:30Z: open verifier-App PRs and their mergeability, and a local merge-tree of each CONFLICTING head against main (facts)"
  - "freshness-checked 2026-09-27 @ b227b4076 (origin/main): the log is a single appended file, no per-record layout exists, the writer and both readers read it by path"
consumers:
  # Authoring PR: each path this brief's implementation edited is routed to this brief
  # (rule 6). Flipped to fixed-here below for every path this PR actually touched; two stay
  # follow-up because Task step 8 (the log's retirement) is conditional and did NOT run this
  # tick — 17 open PRs still touch the log (medici-finance/assay#1802 tracks the retirement).
  - "tools/desk/internal/deskkit/verifyoutcomes.go: fixed-here (desk-supervision/24) — the reader/name choke point (RecordName, ParseRecord, ReadVerifyOutcomes, LatestPerBrief)"
  - "tools/desk/cmd/verifyloop/briefscan.go: fixed-here (desk-supervision/24) — readOutcomeSidecar/readWakeReceipts rewired onto the choke point via readVerifyOutcomeRecords, latest-by-timestamp"
  - "tools/desk/cmd/deskevidence (writer, size-cap override, verified-outcome gates): fixed-here (desk-supervision/24) — --outcome-record, the class guard, receipt validation; the size-cap override is DELETED, not migrated"
  - "statusgen/verifyoutcomes.go, statusgen/load.go and the new `statusgen outcomes` subcommand: fixed-here (desk-supervision/24) — statusgen's own reader/name copy, reservedRegisterNames, statusgen/outcomessplit.go"
  - "statusgen/verifyoutcomes_union_test.go (asserts merge=union on the log): follow-up desk-supervision/24 (this brief; the assertion retires with the log at Task step 8, which is CONDITIONAL and did not run this tick — medici-finance/assay#1802 tracks it — flips to fixed-here then)"
  - ".gitattributes (line 23, merge=union for the log): follow-up desk-supervision/24 (this brief; removed at the retirement step, Task step 8 — conditional, not run this tick, medici-finance/assay#1802 — flips to fixed-here then)"
  - ".gitleaks.toml (SR-1803-1/CR-1803-1 — the sibling `[[allowlists]]` block for the `#1803`/`#1804` per-outcome-record false-positive class): fixed-here (desk-supervision/24) — landed directly by the driver, own login, per the ruling on medici-finance/assay#1804"
  - "docs/streams/verify-outcomes.jsonl: out-of-scope, by design (Task step 7 leaves the log itself byte-for-byte unchanged — the split only ADDS record files under docs/streams/verify-outcomes/; every legacy line has its record file, verified by `statusgen outcomes split --check` exiting 0 on the merged tree rather than by a pinned count, since the log keeps growing while this PR is open). The DELETE half (Task step 8) stays follow-up desk-supervision/24, conditional on medici-finance/assay#1802"
  - "docs/streams/desk-supervision/verify-wake-v1.md and repair-obligation-v1.md (name the appended log as the receipt's home): fixed-here (desk-supervision/24)"
  - "plugins/assay/skills/verify-desk/SKILL.md (the outcome-row paragraph and the Evidence-PR state table's premise): fixed-here (desk-supervision/24)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md (the Evidence-PR re-conflict bullet): fixed-here (desk-supervision/24)"
  - "tools/desk/README.md (deskevidence and verifyloop sections): fixed-here (desk-supervision/24)"
  - "migrations/ (a new adopter migration note for the split): fixed-here (desk-supervision/24) — migrations/0004-v1.0.27-to-v1.0.28-per-file-verify-outcomes.md"
  - "docs/streams/desk-supervision/brief-23-evidence-lander-gatekeeper.md (its scope core admits appended lines of the log and its remerge relies on merge=union): fixed-here (desk-supervision/24) — Task step 9's amendment, brief still todo, version bumped 1 -> 2"
  - ".github/workflows/evidence-automerge.yml: out-of-scope (it admits a verifier-App PR whose every file is under docs/streams/; the record directory sits under docs/streams/, so the lane admits a per-file Evidence PR unchanged — Verify row 10 observes a real one)"
  - "tools/desk/cmd/deskboard: out-of-scope (reads no outcome record; its MERGE-CURR versus RE-REVIEW split changes only as a consequence, because sibling Evidence PRs stop sharing a file)"
  - "tools/desk/cmd/fanoutloop/repair.go and tools/desk/cmd/deskdispatch/repairadmission.go (the repair-obligations.jsonl projection): out-of-scope (same defect class, but its real sink is not armed: verifyloop/repair.go writes a dry-run only. Task step 5's class guard refuses any write to an appended docs/streams/*.jsonl log, so arming that sink as a shared appended file fails red and forces this layout at that time)"
  - "docs/streams/fresh-views/brief-04-shared-append-only-log-discipline-verify-outcomes-jsonl-merge-union-deskevidence-post-write-sha.md: out-of-scope (its #806 half, reporting the forge-returned sha, is independent of the storage layout and stays with it)"
  - "medici-finance/assay#1420 (verifyloop re-lists when no outcome record exists): out-of-scope (a queue-derivation defect independent of layout; this brief keeps 'no record for a brief' meaning exactly what it means today, so that fix applies unchanged to the new reader)"
  - "adopter trees outside this repository that hold their own log: out-of-scope (reached through the migration note of Task step 7, run by each adopter)"
files:
    - tools/desk/internal/deskkit/verifyoutcomes.go
    - tools/desk/internal/deskkit/verifyoutcomes_test.go
    - tools/desk/cmd/verifyloop/briefscan.go
    - tools/desk/cmd/deskevidence/deskevidence.go
    - tools/desk/cmd/deskevidence/main.go
    - tools/desk/cmd/deskevidence/outcome.go
    - tools/desk/cmd/deskevidence/verifiedgate.go
    - tools/desk/cmd/deskevidence/concurrency_test.go
    - statusgen/verifyoutcomes.go
    - statusgen/load.go
    - statusgen/main.go
    - statusgen/outcomessplit.go
    - statusgen/outcomessplit_test.go
    - docs/streams/verify-outcomes/README.md
    - docs/streams/desk-supervision/verify-wake-v1.md
    - docs/streams/desk-supervision/repair-obligation-v1.md
    - plugins/assay/skills/verify-desk/SKILL.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - tools/desk/README.md
    - .gitattributes
    - statusgen/verifyoutcomes_union_test.go
    - docs/streams/verify-outcomes.jsonl
    - "docs/streams/verify-outcomes/*/*.json"
checks:
  - id: "1"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestVerifyOutcomes$'' -count=1 -v -timeout 180s > "${TMPDIR:-/tmp}/b24-r1-1.out" 2>&1 && grep -F -e ''--- PASS: TestVerifyOutcomes'' "${TMPDIR:-/tmp}/b24-r1-1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestVerifyOutcomes'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestVerifyOutcomes`. Fixtures: records only; legacy log only; both, with every log line also present as a record (each outcome read once); a log whose last line for a brief carries an OLDER `ts` than an earlier line (`LatestPerBrief` returns the newer one; a last-line-wins reader fails this fixture); an unreadable record file (error, not a skip); neither layout present (empty, no error); a malformed `brief` (`../x/01`, `X/1`) refused by `RecordName`'
  - id: "2"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/verifyloop/ -run ''^TestOutcomeRecords$'' -count=1 -v -timeout 180s > "${TMPDIR:-/tmp}/b24-r2-1.out" 2>&1 && grep -F -e ''--- PASS: TestOutcomeRecords'' "${TMPDIR:-/tmp}/b24-r2-1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestOutcomeRecords'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestOutcomeRecords`. One fixture tree read three ways (log only, records only, both): identical stuck-flip bucket and identical wake state for every brief'
  - id: "3"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskevidence/ -run ''^TestOutcomeRecordWrite$'' -count=1 -v -timeout 180s > "${TMPDIR:-/tmp}/b24-r3-1.out" 2>&1 && grep -F -e ''--- PASS: TestOutcomeRecordWrite'' "${TMPDIR:-/tmp}/b24-r3-1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestOutcomeRecordWrite'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestOutcomeRecordWrite`. The record lands at the path `RecordName` gives; identical re-write is noop; a different-bytes write to an existing record path exits 5; a `verified` record whose closure is not landed exits 5 exactly as a log line did; a `verify-fail` record is not gated'
  - id: "4"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskevidence/ -run ''^TestAppendedLogWriteRefused$'' -count=1 -v -timeout 180s > "${TMPDIR:-/tmp}/b24-r4-1.out" 2>&1 && grep -F -e ''--- PASS: TestAppendedLogWriteRefused'' "${TMPDIR:-/tmp}/b24-r4-1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestAppendedLogWriteRefused'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestAppendedLogWriteRefused`. A write to `docs/streams/verify-outcomes.jsonl` exits 5 naming #882; so does a write to a planted second log `docs/streams/example-log.jsonl`'
  - id: "5"
    class: ci
    tags: [mutation]
    run: |-
      o=$(mktemp -d) || exit 1; trap 'rm -rf "$o"' 0
      (cd tools/desk && go test ./internal/deskkit/ -run '^TestVerifyOutcomesSingleReader$' -count=1 -v -timeout 180s) > "$o/desk" 2>&1 || { cat "$o/desk"; exit 1; }
      (cd statusgen && go test ./tree/ -run '^TestSoleReaders$' -count=1 -v -timeout 180s) > "$o/statusgen" 2>&1 || { cat "$o/statusgen"; exit 1; }
      grep -h -e '^--- ' "$o/desk" "$o/statusgen"
      find statusgen -maxdepth 1 -name '*.go' ! -name '*_test.go' -exec cat {} + > "$o/root" && test -s "$o/root" || exit 1
      echo "root package of statusgen: $(grep -c verify-outcomes "$o/root") lines name the outcome files"
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestVerifyOutcomesSingleReader'}
      - {kind: stdout, op: contains, value: '--- PASS: TestSoleReaders'}
      - {kind: lines, op: contains, value: 'root package of statusgen: 0 lines name the outcome files'}
      - {kind: exit, op: ==, value: "0"}
    text: 'In each module only the listed files may name the outcome files. In `tools/desk`, `TestVerifyOutcomesSingleReader` passes on the tree and flags its committed fixture with one planted direct reader. In `statusgen`, `TestSoleReaders` passes on the tree, and its pattern must find the direct reader planted beside it. That test leaves out the root package, so the command itself looks there: no file of it other than a test names the outcome files'
  - id: "6"
    class: ci
    tags: [mutation, flow]
    run: 'cd tools/desk && go test ./cmd/deskevidence/ -run ''^TestOutcomeRecordsConcurrentLandingsMergeable$'' -count=1 -v -timeout 180s > "${TMPDIR:-/tmp}/b24-r6-1.out" 2>&1 && grep -F -e ''--- PASS: TestOutcomeRecordsConcurrentLandingsMergeable'' "${TMPDIR:-/tmp}/b24-r6-1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestOutcomeRecordsConcurrentLandingsMergeable'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestOutcomeRecordsConcurrentLandingsMergeable`. In a scratch repository with NO `.gitattributes`: branches A and B are cut from one main; each adds one outcome record AND one Evidence row to a different brief file; A is merged into main; then `git -c core.attributesFile=/dev/null --attr-source=<empty tree> merge-tree --write-tree main B` exits 0 (B stays mergeable with no driver). Negative control in the same test: the same scenario where A and B each append a line to one shared log exits 1, so the proxy can fail'
  - id: "7"
    class: ci
    tags: [mutation]
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      unset GITHUB_ACTIONS; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; s="$d/r/docs/streams"
      mkdir -p "$s/dp" "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" || exit 1
      printf '%s\n' ASSAY_BLESS_LOGIN=ada:1 ASSAY_TRUSTED_LOGINS=ada:1 ASSAY_HOME_REPO=example-org/example-repo ASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public > "$R" && chmod 600 "$R" || exit 1
      printf '%s\n' --- 'stream: dp' 'status: active' 'priority: P1' 'track: platform' 'repo: example-org/example-repo' --- '' '# DP' '' '| # | Brief | Wave | Effort | Status | Verified | Reviewed |' '|---|---|---|---|---|---|---|' > "$s/dp/README.md"
      for n in 05 09 20; do
        echo "| $n | [B$n](brief-$n-x.md) | 0 | S | implemented | — | — |" >> "$s/dp/README.md"
        printf '%s\n' --- 'schema: brief-v2' "brief: dp/$n" "title: B$n" 'gate: model' --- "# B$n" '' '## Verify' '' '| # | Command | Expect |' '|---|---|---|' '| 1 | `true` | exit 0 |' > "$s/dp/brief-$n-x.md"
      done
      printf '%s\n' '{"ts":"2026-09-07T01:19:23Z","brief":"dp/20","outcome":"verified","sha":"67abba1"}' '{"ts":"2026-09-07T01:19:23Z","brief":"dp/09","outcome":"verify-fail","sha":"67abba2"}' '{"ts":"2026-09-07T01:36:11Z","brief":"dp/05","outcome":"verified","sha":"67abba3"}' > "$s/verify-outcomes.jsonl"
      g() { git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false "$@"; }
      keep() { g add -A && g commit -q -m x && g update-ref refs/remotes/origin/main HEAD; }
      lost() { echo "$1: $("$d/sg" --root "$d/r" --lint 2>&1 | grep -c '^PROBLEM: docs/streams/dp/records/09 .*does not hold what the conversion wrote') complaints about the record of dp/09"; }
      git init -q -b main "$d/r" && g remote add origin https://github.com/example-org/example-repo.git && keep || exit 1
      "$d/sg" migrate records-v1 --root "$d/r" > "$d/first" 2>&1 || { cat "$d/first"; exit 1; }
      cat "$s"/dp/records/*/*.jsonl | grep '"kind":"run"' > "$d/runs"; cat "$d/runs"; echo "runs on record: $(grep -c . "$d/runs")"
      keep || exit 1
      "$d/sg" migrate records-v1 --root "$d/r" > "$d/second" 2>&1 || { cat "$d/second"; exit 1; }
      echo "files changed by a second conversion: $(g status --porcelain | grep -c .)"
      lost whole
      grep -v '"kind":"run"' "$s/dp/records/09/import.jsonl" > "$d/cut"; cat "$d/cut" > "$s/dp/records/09/import.jsonl"
      lost 'one record deleted'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'runs on record: 3'}
      - {kind: stdout, op: regex, value: '(?m)^\{.*"brief":"dp/20","at":"2026-09-07T01:19:23Z".*"commit":"67abba1".*"verdict":"pass"'}
      - {kind: stdout, op: regex, value: '(?m)^\{.*"brief":"dp/09","at":"2026-09-07T01:19:23Z".*"commit":"67abba2".*"verdict":"fail"'}
      - {kind: stdout, op: regex, value: '(?m)^\{.*"brief":"dp/05","at":"2026-09-07T01:36:11Z".*"commit":"67abba3".*"verdict":"pass"'}
      - {kind: lines, op: contains, value: 'files changed by a second conversion: 0'}
      - {kind: lines, op: contains, value: 'whole: 0 complaints about the record of dp/09'}
      - {kind: lines, op: contains, value: 'one record deleted: 1 complaints about the record of dp/09'}
    text: 'The command `outcomes split` is gone, and `statusgen` names `migrate records-v1` in its place. In a made-up repository whose old log holds three results that no page repeats, that command puts each line on record once, with its brief, time, commit and verdict. A second run changes no file. When the record of one line is then deleted, the lint names its place, and it said nothing about it before'
  - id: "8"
    class: host
    tags: [dereference]
    run: |-
      log=docs/streams/verify-outcomes.jsonl; n=0; bad=0
      test -d docs/streams/verify-outcomes || { echo 'the folder of the records is missing'; exit 1; }
      test -e "$log" || { echo 'the old log is retired: nothing to check'; exit 0; }
      sum() { if command -v sha256sum > /dev/null; then sha256sum; else shasum -a 256; fi; }
      field() { printf '%s\n' "$l" | sed -n "s/^{\(.*[,{ ]\)*\"$1\": *\"\([^\"]*\)\".*/\2/p"; }
      while IFS= read -r l || test -n "$l"; do
        test -n "$l" || continue
        n=$((n+1)); b=$(field brief); t=$(field ts | tr -d ':-'); h=$(printf '%s\n' "$l" | sum | cut -c1-12)
        f="docs/streams/verify-outcomes/${b%/*}/${b##*/}-$t-$h.json"
        printf '%s\n' "$l" | cmp -s - "$f" || { bad=$((bad+1)); echo "no record for line $n: $f"; }
      done < "$log"
      echo "lines of the old log: $n, without their record: $bad"
      test "$n" -gt 0 && test "$bad" = 0
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^(lines of the old log: [1-9][0-9]*, without their record: 0|the old log is retired: nothing to check)$'}
    text: 'on merged main: every line of the old log (if the log still exists) has its record file, under the name that its brief, its time and the digest of its bytes give, with bytes equal to the line plus `\n`; if step 8 retired the log, exit 0 with nothing to check. The command `outcomes split --check` that said this is gone, so the check compares the files itself'
  - id: "9"
    class: ci
    run: d=$(mktemp -d) && trap 'rm -rf "$d"' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; mkdir -p "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" && printf 'ASSAY_BLESS_LOGIN=ada:1\nASSAY_TRUSTED_LOGINS=ada:1\nASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public\n' > "$R" && chmod 600 "$R" && git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/example-org/example-repo.git && "$d/statusgen" init --root "$d/r" > "$d/init" 2>&1 || exit 1; c() { git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid commit -q -m x && git -C "$d/r" update-ref refs/remotes/origin/main HEAD; }; c || exit 1; l() { echo "## $1"; mkdir -p "$d/r/docs/streams/$1/example"; "$d/statusgen" --root "$d/r" --lint 2>&1 | grep -E "^(PROBLEM|LINT)"; rm -rf "$d/r/docs/streams/$1"; }; l verify-outcomes; l other-folder; exit 0
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)\A## verify-outcomes\nLINT: PASS\n## other-folder\n'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: docs/streams/other-folder .*README\.md'}
    text: In a new, empty repository a folder docs/streams/verify-outcomes without a README passes the lint, and nothing is said about it. A folder of any other name without a README must be reported.
  - id: "10"
    class: host
    tags: [dereference, flow, risk-bearing]
    run: 'f=''map(select(any(.files[]; .path | startswith("docs/streams/verify-outcomes/"))))'' && m=$(gh pr list -R medici-finance/assay --state merged --limit 100 --json number,mergedAt,files --jq "$f | max_by(.mergedAt) // empty | \"\(.number) \(.mergedAt)\"") || exit 3; { test -n "$m" || { echo "could-not-check: no merged pull request with an outcome record"; exit 3; }; } && s=$(gh pr list -R medici-finance/assay --state open --limit 100 --json number,createdAt,files --jq "$f | map(select(.createdAt < \"${m#* }\")) | max_by(.createdAt) // empty | .number") || exit 3; { test -n "$s" || { echo "could-not-check: no sibling is still open"; exit 3; }; } && echo "pair: #$s is open, #${m% *} merged while it was" && g=$(gh pr view "$s" -R medici-finance/assay --json mergeable --jq .mergeable) || exit 3; echo "$g" && { test "$g" != UNKNOWN || exit 3; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^pair: #[0-9]+ is open, #[0-9]+ merged while it was$'}
      - {kind: lines, op: contains, value: MERGEABLE}
      - {kind: exit, op: unknown, value: "3"}
    needs: [forge]
    text: 'The row reads the live forge''s mergeability of a real pull request, so a runner executes it on a host with forge access; a network-off lane cannot run it. Precondition: `SIBLING_PR` is exported as the number of an Evidence PR written with `--outcome-record` that is still open after another such PR, open at the same time, merged. With `SIBLING_PR` unset the command exits non-zero instead of reading the current branch''s PR. If no such pair has existed yet, or no forge is reachable, record could-not-check with the date; never a pass'
    unmatched:
      - 'That a CONFLICTING answer comes from the outcome record and not from another file: the reviewer reads the pull request.'
  - id: "11"
    class: ci
    run: '! grep -rn ''verifyOutcomesMaxBytes'' tools/desk/cmd/deskevidence/'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (the override is gone; a record rides the general cap)
  - id: "12"
    class: ci
    tags: [dereference]
    run: '(d=$(mktemp -d) && trap ''rm -rf -- "$d"'' 0 && o="$d/consumers.out" && go build -C statusgen -o "$d/statusgen" . && "$d/statusgen" --root . --consumers --brief desk-supervision/24 --delivery c248703b0bab5020a6e592d66150a45cee32212d --base b7899516cb45d41286eb37aeeed7df887ea2fb33 > "$o" && cat "$o" && grep -Fx -- ''summary: 11 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and exactly 11 corroborated, 0 disproved, 9 unchecked. The two conditional self-routes and the seven out-of-scope entries remain explicit review obligations.
  - id: "13"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskevidence/ -run ''^TestReceiptInputsCoverDeliverables$'' -count=1 -v -timeout 180s > "${TMPDIR:-/tmp}/b24-r13-1.out" 2>&1 && grep -F -e ''--- PASS: TestReceiptInputsCoverDeliverables'' "${TMPDIR:-/tmp}/b24-r13-1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestReceiptInputsCoverDeliverables'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestReceiptInputsCoverDeliverables`. A receipt whose `inputs` holds only the brief and `tool` for a brief whose `files:` names two existing files exits 5 naming the missing path; one key per file passes; a directory entry needs one `file:` key under it; a `(planned)` path absent at the record''s `sha` is not required; the brief is read at the record''s `sha`, not the working tree (a fixture whose working-tree brief lists a different file than the brief at `sha` is judged by the latter)'
  - id: "14"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskevidence/ -run ''^TestReceiptBlockerRef$'' -count=1 -v -timeout 180s > "${TMPDIR:-/tmp}/b24-r14-1.out" 2>&1 && grep -F -e ''--- PASS: TestReceiptBlockerRef'' "${TMPDIR:-/tmp}/b24-r14-1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestReceiptBlockerRef'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestReceiptBlockerRef`. `desk to file`, an `action: …` sentence and an empty value each exit 5; `#1546`, `example-org/example#12` and an issue URL pass when the stubbed forge has them; a well-formed `#999999` the forge does not have exits 5; a forge read error exits 6'
  - id: "15"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskevidence/ -run ''^TestReceiptBriefHashAsLanded$'' -count=1 -v -timeout 180s > "${TMPDIR:-/tmp}/b24-r15-1.out" 2>&1 && grep -F -e ''--- PASS: TestReceiptBriefHashAsLanded'' "${TMPDIR:-/tmp}/b24-r15-1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestReceiptBriefHashAsLanded'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestReceiptBriefHashAsLanded`. A brief revision equal to the pre-Evidence copy (the brief at the record''s `sha`) exits 5, naming the path and both hashes; the hash of the target branch''s copy, which carries the Evidence append, passes; a branch copy that cannot be read exits 6. A second fixture pins the reader side: `RootRevisionReader.Revision` over the merged tree returns the as-landed hash, so a receipt the writer accepted holds (does not fire) right after landing'
---

# Brief 24 — One file per verify outcome

## Context

files:
- **add** `tools/desk/internal/deskkit/verifyoutcomes.go` (planned) + `tools/desk/internal/deskkit/verifyoutcomes_test.go` (planned) — the desk-side reader choke point and the record-name function.
- **edit** `tools/desk/cmd/verifyloop/briefscan.go` — `readOutcomeSidecar` (line 240) and `readWakeReceipts` (line 384) read through the choke point.
- **edit** `tools/desk/cmd/deskevidence/deskevidence.go`, `tools/desk/cmd/deskevidence/main.go`, `tools/desk/cmd/deskevidence/outcome.go`, `tools/desk/cmd/deskevidence/verifiedgate.go` and tests — the per-record writer, the class guard, the cap override retired.
- **add** `tools/desk/cmd/deskevidence/concurrency_test.go` (planned) — the mergeability proxy test.
- **edit** `statusgen/verifyoutcomes.go`, `statusgen/load.go` (line 64, `reservedRegisterNames`), `statusgen/main.go` (subcommand dispatch); **add** `statusgen/outcomessplit.go` (planned) + `statusgen/outcomessplit_test.go` (planned).
- **add** `docs/streams/verify-outcomes/*/*.json` (the split records, one directory per `<stream>`) and `docs/streams/verify-outcomes/README.md` (planned) (declares "register, not a stream").
- **edit** `docs/streams/desk-supervision/verify-wake-v1.md`, `docs/streams/desk-supervision/repair-obligation-v1.md`, `plugins/assay/skills/verify-desk/SKILL.md`, `plugins/assay/skills/pr-review-desk/SKILL.md`, `tools/desk/README.md`.
- **add** — `migrations/0004-<from>-to-<to>-per-file-verify-outcomes.md` (planned; the version span is the release that carries this change).
- **edit at retirement (Task step 8)** `.gitattributes`, `statusgen/verifyoutcomes_union_test.go`; **delete** `docs/streams/verify-outcomes.jsonl`.
- **add** — `changelog/<branch>.md` — the fragment this repo enforces.

facts (2026-09-27 @ b227b4076; re-establish from the named files and commands at pickup):
- **Why the union driver does not help.** `.gitattributes:23` sets
  `docs/streams/verify-outcomes.jsonl merge=union`. The forge computes a PR's mergeability and
  performs its merge server-side, and applies no `.gitattributes` merge driver there. Live read
  2026-09-27: 40 open verifier-App PRs, 19 `CONFLICTING`, the oldest opened 2026-09-17. For each of
  the 19 heads, `git merge-tree --write-tree` against main is clean (exit 0) with the repository's
  attributes, and conflicts (exit 1) on exactly one path, `docs/streams/verify-outcomes.jsonl`,
  with attributes disabled (`git -c core.attributesFile=/dev/null --attr-source=<empty tree>
  merge-tree --write-tree`). The attribute-free local merge is therefore a faithful proxy for the
  forge's verdict on this conflict.
- **Lineage.** `merge=union` landed on 2026-09-07 (7aa97b7db, #588). fresh-views/04 (authored
  2026-09-16, still `todo`) planned the same attribute for #882; its freshness line says the
  attribute was absent at e9fa19d3, but 7aa97b7db is an ancestor of e9fa19d3 and the line is
  present there. What it fixed: local merges and `git merge` by a desk. What it did NOT fix: the
  forge's mergeability and merge of a PR, which is the path every Evidence PR takes on a
  PR-required main.
- **Readers are position-dependent.** `verifyloop`'s `readOutcomeSidecar` (briefscan.go:240) and
  `readWakeReceipts` (briefscan.go:384) keep the LAST line per brief ("the log is append-only, so
  the last line for a brief is its current outcome"). A union merge orders lines by merge order,
  not by time: the committed log (46 rows) is out of `ts` order at 7 places. No brief's current
  outcome is wrong today, by luck of which lines interleaved.
- **The other reader is prepared but unused.** `statusgen/verifyoutcomes.go` holds a
  rotation-aware union reader (glob `verify-outcomes*.jsonl`, line 26) written for #1338; `git
  grep` finds no non-test caller of `readVerifyOutcomesUnion` or `verifyOutcomesShardPaths`.
- **The writer.** `deskevidence` commits one file per call through the forge's contents API.
  `maxBytes` (deskevidence.go:16) is 256 KiB; the log gets its own 4 MiB override
  (`verifyOutcomesMaxBytes`, line 43) through `isVerifyOutcomesSidecar` (line 63), because a
  fleet-wide log reached 291722 bytes and every append was refused (#1338). `.jsonl` targets get
  `--append-only` (refuse a shrink) automatically. `guardVerifiedOutcomes` (outcome.go:23) and
  `gateVerifiedSidecarLanding` (verifiedgate.go:152) parse the ADDED lines of the log to gate
  `"outcome":"verified"` records on a lint-valid closure.
- **Board generation.** statusgen walks `docs/streams/*/` as streams and complains about a
  directory with no README unless its name is in `reservedRegisterNames` (load.go:64) or its README
  declares "register, not a stream". `verifyloop` skips a directory with no README.
- **The Evidence auto-merge lane** (`.github/workflows/evidence-automerge.yml`) admits a verifier-App
  PR whose every changed file is under `docs/streams/` and is not `STATUS.md` or
  `docs/streams/FINDINGS.md`.
- **Record shape today.** Each row is one JSON object: `ts` (RFC 3339, second precision, `Z`),
  `brief` (`<stream>/<NN>`), `outcome`, `sha`, and optional wake-receipt fields
  (verify-wake-v1). 46 rows, 38 briefs, no duplicate lines, no duplicate (`brief`, `ts`) pair.
- **Receipts carry three recurring defects** (#882 comment, 2026-09-27; `verify-wake-v1.md` §Fields).
  (a) `inputs` names only the brief and `tool`, not the deliverable files the "declared input scope"
  requires, so a fix to a deliverable never wakes the hold (blocking on #1710 and #1712; log lines
  24, 35, 40, 41, 43 and 44 have the same shape). (b) `blocker_ref` is free text ("desk to file", or
  an `action: …` sentence) where the field requires an issue, PR or action reference. (c) the
  brief's `file:` revision does not match the brief as it lands. The wake reader
  (`deskkit.RootRevisionReader.Revision`, verifywake.go:355-373) takes the SHA-256 of the declared
  file in the root's working tree after the merge, and that copy includes the Evidence PR's own
  append to the brief. A receipt that hashed the pre-Evidence brief (for example the copy at the
  receipt's `sha`) therefore fires `relevant-input-changed` the moment it lands (reproduced on
  #1709; #1712 hit the same class through a later edit on main). The receipt already landed for
  desk-supervision/04 hashes the brief as it landed. The skill now states all three as procedure;
  nothing in the writer checks them.
- **The forge's directory listing is bounded.** The contents API lists at most 1,000 entries per
  directory (GitHub REST documentation; re-check at pickup), so one flat directory of records would
  stop being listable by a forge-side reader long before it stopped being a valid git tree.

layering: flat-tool change across existing components, no new boundary. The one new piece of
logic worth isolating is the pure record layer in deskkit (name a record from its bytes; parse a
record; union the legacy log with record files and dedupe by digest; pick the latest per brief by
timestamp), tested with no forge and no git. `statusgen` keeps its own copy of the read half because
it is a separate Go module (the same constraint `verifyOutcomesGlobPattern`'s comment records); a
structural test in each module pins that module's single reader (Task step 6).

**The record layout (decided here).** One outcome is one new file:

```
docs/streams/verify-outcomes/<stream>/<NN>-<YYYYMMDDTHHMMSSZ>-<digest12>.json
```

- `<stream>` and `<NN>` come from the record's `brief` field, validated as
  `^[a-z0-9][a-z0-9-]*$` and `^[0-9]+$`; any other shape is refused, never sanitised.
- `<YYYYMMDDTHHMMSSZ>` is the record's `ts`, compacted, so a directory listing reads in time order.
- `<digest12>` is the first 12 hex digits of the SHA-256 of the file's exact bytes (the record's one
  JSON line plus a trailing newline).
- The content is exactly today's row, one line, unchanged schema. A migrated record's bytes equal
  its old log line plus `\n`, so the digest of a migrated file and of its source line agree.

Why this naming. It is collision-free across concurrent PRs: two PRs create the same path only when
they carry byte-identical content for the same brief at the same second, which is the same outcome,
and two identical adds merge cleanly. The digest, not the verified commit sha, is the uniqueness
term, because one brief is legitimately recorded twice at one merged sha (a re-issued outcome after
an Evidence correction note is in the log today). The per-stream directory keeps each directory
small enough for a forge listing (facts) and makes "every record for one brief" a single directory
read with a name prefix. Records are immutable: a correction is a new record, never an edit.

risk cross-read: `tools/desk/internal/deskkit/` is a security-path trigger in this repository. The
answers stay no: the new deskkit file is a read-side parser of outcome records, it adds no identity,
token or permission, and the writer keeps its existing identity and every existing gate.

single-point-of-failure: not a core-system brief under the stream's definition (no money, auth or
identity surface). For the record: the ONE control keeping a record from being lost or double-read
is the reader choke point; behind it sit the digest dedupe (a record present in both layouts is read
once) and the per-module structural test that fails when any other code opens the outcomes path.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task
  instructions; the deliverable is a draft PR opened by the desk verbs.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Record layer (deskkit).** Add `RecordName(recordBytes) (path, error)`,
   `ParseRecord`, and `ReadVerifyOutcomes(root) ([]OutcomeRecord, error)`. `ReadVerifyOutcomes`
   reads every record file under `docs/streams/verify-outcomes/` AND every line of any legacy
   `docs/streams/verify-outcomes*.jsonl`, dedupes by the digest of the canonical bytes (trimmed line
   plus `\n`), and returns records with their source. Add `LatestPerBrief(records)`: the newest `ts`
   wins, ties broken by the lexically greatest record name. Line position is never an input. An
   absent directory and an absent log together are an empty set, not an error; an unreadable file is
   an error (could-not-check), never a skipped record.
2. **Readers.** Rewire `readOutcomeSidecar` and `readWakeReceipts` onto `ReadVerifyOutcomes` +
   `LatestPerBrief`, keeping their return shapes. Rewire `statusgen/verifyoutcomes.go` to the same
   rules (its own copy; separate module). Add `verify-outcomes` to `reservedRegisterNames` and add
   `docs/streams/verify-outcomes/README.md` (planned) declaring "register, not a stream". Then grep every
   walker of `docs/streams` in `statusgen/` and `tools/desk/` (`os.ReadDir` / `filepath.Glob` /
   `WalkDir` on that path) and confirm each skips the register; record the list in the PR body.
3. **Writer.** Add `deskevidence <owner/repo> <branch> --outcome-record <local-file> [--root <dir>]`.
   It reads one JSON object, computes the record path with `RecordName`, and commits a NEW file at
   that path. An existing file with identical bytes is a noop; an existing file with different bytes
   is refused (exit 5: records are immutable). The verified-outcome gates (`guardVerifiedOutcomes`,
   `gateVerifiedSidecarLanding`) apply to a record whose `outcome` is `verified` exactly as they apply
   to an added log line today; a `verify-fail` or `blocked` record is not gated, as today.
   **Receipt validation.** For a record carrying `wake_schema: verify-wake-v1`, the writer also
   refuses (exit 5, naming the field) when:
   - **(a)** `inputs` omits a declared deliverable. The declared set is every backticked
     repo-relative path in the brief's `## Context` `files:` block, read from the brief AT the
     record's `sha`. A path that is a file at that sha needs its own `file:<path>` key; a path that
     is a directory needs at least one `file:` key under it; a path absent at that sha (a `(planned)`
     file not yet written) is not required.
   - **(b)** `blocker_ref` is not a reference: it must match `#<N>`, `<owner>/<repo>#<N>`, or a forge
     URL to an issue, pull request or workflow run. A URL is parsed into owner, repository and
     number, and never fetched as a URL. The writer then reads that issue, PR or run only through the
     configured forge API. A number that does not exist is refused; a read that fails is
     could-not-check (exit 6), never a pass.
   - **(c)** the brief's own `file:` revision is not the SHA-256 of the brief AS IT LANDS: the copy
     on the target branch at write time, which already carries this landing's Evidence append. The
     writer reads that copy from the forge and compares. The outcome record is therefore the last
     write of a landing, after every edit to the brief on that branch. A later edit to the brief on
     the branch makes the record stale, and a re-issued record is the fix.

   An unreadable brief (at the record's `sha` for (a), or on the target branch for (c)) is exit 6. A record without `wake_schema` (a legacy-shape
   `verified` or `verify-fail` row) is not receipt-validated, as today.
4. **Retire the size-cap class.** Delete `verifyOutcomesMaxBytes`, `verifyOutcomesGlobPattern` and
   `isVerifyOutcomesSidecar`'s cap use; a record is bounded by the general `maxBytes`, which a
   single outcome is nowhere near. #1338 is closed by this step.
5. **Class guard.** Name the defect class in the PR body: *a record that concurrent PRs each add is
   stored as lines appended to one shared file, so the forge's server-side merge (which applies no
   merge driver) conflicts every sibling.* `deskevidence` REFUSES (exit 5) any write to a file
   matching `docs/streams/*.jsonl`, naming this brief, so the class cannot reopen through the writer
   for this log or any sibling log (the repair-obligation projection included).
6. **Choke-point guard.** One structural test per module: walk the module's non-test Go files and fail
   naming any file other than the allow-listed reader (and, in tools/desk, the writer) that contains
   the literal `verify-outcomes`. Each test carries a committed positive-control fixture under
   `testdata/` with one planted direct reader it must flag.
7. **Migration.** Add `statusgen outcomes split --root <dir> [--check]`. It writes one record file per
   legacy log line (verbatim bytes plus `\n`), is idempotent (a second run writes nothing), leaves the
   log in place, and with `--check` exits 1 naming any line that has no record file. Run it on this
   repository and commit the records. The log stays, frozen: no writer appends to it (step 5), and
   the reader dedupes the copies. Add the adopter migration note under `migrations/` (an
   `ensure-line` into `docs/UPGRADING.txt` naming the command, in the shape of migration 0003):
   upgrade the desk tools, run the split, then retire the log once no open PR touches it.
8. **Retirement (conditional).** At merge time, read the open PRs touching the log
   (`gh pr list --state open --json number,files`). If none, run the split once more to pick up any
   late line, then in the same PR delete `docs/streams/verify-outcomes.jsonl`, delete
   `.gitattributes:23` and its comment block, and retire the merge=union assertion in
   `statusgen/verifyoutcomes_union_test.go`. If any open PR still touches the log, do NOT delete it
   (that would turn every such PR modify/delete CONFLICTING one more time); file a follow-up issue,
   `help wanted`, naming the step and the open PRs, and say so in the PR body. Either way record which
   branch was taken.
9. **Brief 23.** If desk-supervision/23 is not yet implemented, amend its outcome-log clauses in this
   PR: the admissible outcome change becomes "one NEW file under `docs/streams/verify-outcomes/`
   whose name `RecordName` reproduces from its bytes", and the `merge=union`-dependent remerge
   fixtures and live row 19 (c) are re-stated on that basis; bump its `version:`. If it is already
   implemented, make the same change in its scope core and audit instead.
10. **Docs and skills.** Update `verify-wake-v1.md`, including its `inputs` field wording ("revision
    observed at receipt time" becomes the brief's revision as it lands, Evidence append included, which
    is what the wake reader hashes), and `repair-obligation-v1.md` (where a receipt
    lives), `tools/desk/README.md` (deskevidence usage, verifyloop's read), and the skills:
    - `plugins/assay/skills/verify-desk/SKILL.md`: the outcome paragraph ("append one row to the append-only sidecar …")
      becomes "write one outcome record with `deskevidence --outcome-record`"; the description line
      naming the log names the record directory.
    - Both skills: the verify-desk Evidence-PR state table (PR lane step 4) and the pr-review-desk
      bullet "Evidence PRs re-conflict by design" say the shared log is why Evidence PRs re-conflict.
      Once this lands, rewrite both to say that sibling Evidence PRs no longer conflict on outcomes,
      keep the state table and its owners for any other conflict, and say that a CONFLICTING
      Evidence PR now means a real content conflict.
    - `plugins/assay/skills/verify-desk/SKILL.md`, "Writing a receipt: three fields reviewers keep bouncing": keep the
      three procedure rules and add that `deskevidence --outcome-record` now refuses a receipt that
      breaks any of them, naming the field.

## Verify (executable — no prose-only DoD items)

Pre-mortem (failure mode → row):

| Failure mode | Caught by |
|---|---|
| Per-file records still conflict on the forge (two PRs pick the same path, or another shared file is hit) | row 6 (driver-free proxy), row 10 (a real pair) |
| The proxy itself cannot fail, so row 6 is green by construction | row 6 negative control |
| A record present in both layouts is counted twice during the transition | row 1 (both-layouts fixture), row 2 |
| "Latest outcome" still depends on position | row 1 (older-last fixture) |
| Some reader still opens the log by path and goes blind after retirement | row 5 (both modules), plus the Task step 2 walker list for directory walkers |
| The board generator treats the new directory as a broken stream | row 9 |
| A writer or a new sink appends to a shared `.jsonl` again | row 4 (planted second log) |
| The migration loses or rewrites a row | row 7 (every line is on record once), row 8 (every line has its record, with the same bytes) |
| Retirement deletes the log under open Evidence PRs and re-conflicts them all | Task step 8's open-PR read; review-only (the PR body records which branch was taken) |
| Brief 23 lands with a scope core that rejects per-file records | Task step 9; review-only (a human-gated brief's amendment is read by its gate) |
| A receipt still lands with a narrow `inputs`, a free-text `blocker_ref`, or a brief hash that is not the brief as it lands | rows 13, 14, 15 |
| The deliverable check reads the brief from the wrong tree and passes a receipt it should refuse | row 13 (working-tree-versus-`sha` fixture) |
| The writer's as-landed hash and the wake reader's hash disagree, so an accepted receipt still fires on landing | row 15 (the reader-side fixture over the merged tree) |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
### Non-implementer verifier run — VERIFY: PASS on behaviour, held — 1/15 witness-clear, rows 1–7 and 9–15 held — 2026-09-30 claude-opus-5-5-verifier

Runner is not the implementer. Isolated worktree at merged main `b89b3957225e227e69d5b5ec7949344f580d9966` (HEAD == the forge's `commits/main`, cross-checked), host darwin/arm64, go1.27.1; tree clean before and after. Implementing change: #1803 (squash c248703b0). `gate: model`, all four risk answers `no`. Status stays `implemented`: 13 rows are `check:ci` and their network-off witness cannot run on a darwin host (#1800); row 10's literal command can no longer print `MERGEABLE` (every qualifying sibling pair has merged) and row 12's literal `--consumers` run corroborates nothing on merged main (#1281 class). Every row's direct run passed.


RISK-VALUE (trigger fires on the tools/desk/internal/deskkit/ path; none irreversible):

- RISK-VALUE: DERIVED — `RecordDigest` truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:111 — the brief pins "first 12 hex digits"; a path collision needs the same brief, the same second and a 48-bit match, and the writer refuses rather than overwrites. The reader dedupes on the same 48 bits across all briefs: birthday bound ~1.8e-7 at 10^4 records.
- RISK-VALUE: DERIVED — `outcomeStreamRe` / `outcomeNumRe` @ tools/desk/internal/deskkit/verifyoutcomes.go:54-55 — the brief's own patterns verbatim; no `/` or `.` admitted, so a record path cannot leave its stream dir; `UnderOutcomeRecordsDir` re-checks independently.
- RISK-VALUE: DERIVED — ts compaction `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:164 — lossless for second-precision RFC 3339 Z and lexically time-ordered, as the brief requires.

Findings: (a) `MaxClockSkew` / future-ts exclusion and `UnderOutcomeRecordsDir` exceed the Task list but trace to the #1803 security review — not a defect. (b) Advisory: `ReadVerifyOutcomes` dedupes on the 12-hex digest globally; keying on the full digest (or brief + digest) would close the negligible collision drop at no cost. (c) Task step 4 says #1338 closes with this step; #1338 is still open — the code half is satisfied (row 11, c248703b0). (d) Task step 8's retirement was not taken; the log and `.gitattributes` union line remain, tracked by #1802.

### 2026-10-02 desk dispatch — Non-implementer verifier re-run — 2026-10-02 23:00 UTC — VERIFY: BLOCKED (15/15 rows pass by hand; witness 1/15)

Run at: 2026-10-02T23:00:03Z (UTC). Merged main `e1d99484ffd9`, detached worktree, clean before and after. darwin/arm64, go1.27.1, git 2.56.0, throwaway HOME. The runner is not the implementer. Implementing change: #1803 (squash c248703b0). `gate: model`, all four risk answers `no`. Status stays `implemented`. The previous record (2026-09-30 at `b89b3957225e`) was `blocked` on #1800. Changes since then: row 10 now has a live qualifying pair and its literal command prints `MERGEABLE`. Rows 10 and 12 are now tracked as check-definition items on #1927. The witness image's git version (row 6) is tracked on #1926. The brief's code paths are unchanged apart from the outbound-check refactor at the deskevidence write seam (#1919, #2024). Every test row was re-run green.


**Execution witness** (`statusgen verifyrun --brief <brief> --dry-run`, exit 2): 1 of 15 rows proven (row 8 pass).
- Rows 1–7, 9 and 11–15 are check:ci rows. On a darwin host they record could-not-run because there is no network-off sandbox (#1800).
- Row 10 records fail with exit 2. The witness takes the first code span in the command cell, `--outcome-record`, as the command, because the cell opens with prose. This is a check-definition defect (#1927).
- On the Linux witness, row 6 also depends on the image's git version (#1926).

**Mutation check** (scratch clone, never the verify worktree). Each mutation below turned its row red:
- last-line-wins in the latest-per-brief reduction: row 1
- reader skips the record directory: row 2
- immutable refusal removed: row 3
- class guard narrowed to the one legacy log: row 4
- planted direct reader in each module: row 5
- split drops the trailing newline: row 7
- a legacy line's record deleted: row 8 exits 1
- register README and reserved name removed: row 9 lint FAIL
- deliverable and directory omission allowed: row 13
- not-found and read-error tolerated: row 14
- hash mismatch tolerated: row 15

Row 11 exits 1 at the implementing commit's parent (4 matches).

Non-discriminating: row 6. Its test writes hand-picked record paths and never calls RecordName. A RecordName that collapses every record onto one shared path keeps rows 1, 3 and 6 green. Row 10's live pair partly covers this. Row 12's literal command is vacuous on merged main.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible):

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ verifyoutcomes.go:111 (desk module), mirrored at statusgen verifyoutcomes.go:156. The brief pins "first 12 hex digits". A path collision needs the same brief, the same second and a 48-bit match, and the writer refuses rather than overwrites. Global dedupe birthday bound is about 1.8e-7 at 10^4 records.
- RISK-VALUE: DERIVED — brief key patterns `^[a-z0-9][a-z0-9-]*$` and `^[0-9]+$` @ verifyoutcomes.go:54-55 (desk), statusgen verifyoutcomes.go:111-112. These are the brief's own patterns verbatim. Neither admits `/` or `.`, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout `20060102T150405Z` @ verifyoutcomes.go:164 (desk), statusgen verifyoutcomes.go:200. It is lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = 5 * time.Minute @ verifyoutcomes.go:277 (desk), copied by hand at statusgen verifyoutcomes.go:297. It came from the #1803 security review (SR-1803-2), not from the brief. No source derives 5 minutes against expected writer clock skew. It is a reversible operational knob: if too small, legitimate records are refused; if too large, a future-dated record shadows the real outcome for up to that window. The two copies are equal today but nothing ties them together.
- Pre-existing, unchanged: the general write cap `maxBytes` = 256 KiB (deskevidence.go:16). The 4 MiB log override was deleted, which row 11 confirms.

Open items still outstanding: #1338 is still open (its code half is met at c248703b0). The Task step 8 retirement was not taken (#1802).

VERIFY: BLOCKED — all 15 rows pass by hand at e1d99484ffd9, but the execution witness proves 1/15: 13 check:ci rows cannot run on a darwin host (#1800), rows 10 and 12 cannot pass as written (#1927), and row 6 also needs a newer git in the witness image (#1926); status stays implemented

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-04 claude-opus-5-5-verifier

Run at 2026-10-04 09:10–09:23 UTC against merged main `70deba75a5775d50574695d2fb24efeb757c552f`, in a detached worktree that was clean before the run. Host: darwin/arm64, go1.27.1, git 2.56.0. The runner is not the implementer. Implementing change: #1803 (squash c248703b0). `gate: model`, all four risk answers `no`. Status stays `implemented`. The previous record (`blocked` at `e1d99484ffd9` on #1800) went stale.

Why this re-run: three declared inputs changed on main after `e1d99484ffd9`: the verify-desk skill, the pr-review-desk skill and the desk-tools README (10 commits, for example #2062, #2117, #2126, #2138, #2141 and #2135). None of them touches the per-file outcome text this brief verifies. The verify-desk diff changes the deskack wording, the comms cutover wording and the inline-code status rule. The pr-review-desk diff changes the scan-refusal STOP, deskack and comms. The README diff changes deskpr, deskroster, the roster beacon and comms. The brief-24 text is still in place: verify-desk describes the receipt refusal and the outcome-record paragraph, and says an Evidence PR on the per-file layout "no longer conflicts on outcomes". pr-review-desk says a CONFLICTING per-file Evidence PR "now means a real content conflict". The README keeps its `--outcome-record` section and the verifyloop read. The brief's code paths are byte-identical between `e1d99484ffd9` and `70deba75a577`: the deskevidence command, the deskkit verify-outcomes and verify-wake files, the verifyloop command, statusgen's verify-outcomes, outcomes-split and load files. The input change is therefore wake noise for this brief.

What changed in this run: the execution witness ran in a Linux container, so the check:ci rows no longer depend on the darwin host (#1800). Row 6's negative control runs on git 2.47, which accepts `--attr-source`. The exit-129 shape tracked on #1926 therefore does not apply to this witness. The witness proves 13 of 15 rows. Row 12 passes only vacuously on merged main (nothing to corroborate), so it is held, not proven (#1281 / #1927). Row 10 fails, because of the check-definition defect tracked on #1927.


**Execution witness (Linux).** Command: `statusgen verifyrun --brief docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md --timeout 300s`, then `statusgen verifyrun --check` on the same brief. Re-run 2026-10-04 09:52:53–09:54:47 UTC. The statusgen binary was built inside the container from the clone's own source at `70deba75a577` (linux/arm64). It ran in the locally cached image golang:1.25-trixie (digest 2c4c60ef415f…, go1.25.14, git 2.47.3) with `--network none`, GOFLAGS=-count=1, GOPROXY=off, GOSUMDB=off, GOTOOLCHAIN=local and the host module cache mounted read-only. No image was pulled. Seccomp was unconfined so that statusgen's own `unshare --net --map-root-user` sandbox could start. The checkout was a throwaway clone, detached at `70deba75a577`, with origin/main set to that sha, and clean before the run. The only other mount was the house roster file, read-only. No credentials, tokens or PEMs were mounted. The container's git identity was set to the verifier App's name and noreply email (container-global, discarded with the container). The `(on-behalf-of human:ian)` annotation in the Runner cells below was rendered by statusgen itself from the mounted roster. The pinned harness image (desk-tools v1.0.29) is not cached on this host, so `--in-container` was not used. The darwin host witness is not carried here: there, rows 1–7, 9 and 11–15 could not run (#1800), row 8 passed and row 10 failed.

Correction: an earlier copy of this witness had the on-behalf-of annotation inserted by hand; this table is the unedited output of a re-run with the roster mounted read-only.


**verifyrun --check summary** (Linux witness above, same container): `docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md: 14 pass, 1 fail, 0 could-not-run/missing (of 15 Verify rows)`, exit 1. Row 10 fails with exit 2 because the witness takes the first code span in the command cell, `--outcome-record`, as the command, since the cell opens with prose. This is the check-definition defect tracked on #1927. Row 12's witness pass is the vacuous merged-main run described in row 12 above, which is also on #1927.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible; the literals and their line numbers are unchanged at `70deba75a577`):

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:111, mirrored at statusgen/verifyoutcomes.go:156. The brief pins "first 12 hex digits". A path collision needs the same brief, the same second and a 48-bit match, and the writer refuses rather than overwrites.
- RISK-VALUE: DERIVED — `outcomeStreamRe` = `^[a-z0-9][a-z0-9-]*$` and `outcomeNumRe` = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:54-55 and statusgen/verifyoutcomes.go:111-112. These are the brief's own patterns verbatim. Neither admits `/` or `.`, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:164 and statusgen/verifyoutcomes.go:200. It is lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order.
- RISK-VALUE: NAMED, NOT DERIVED — `MaxClockSkew` = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:277, hand-copied as `maxClockSkew` at statusgen/verifyoutcomes.go:297. It comes from the #1803 security review, not from the brief. No source derives it. It is a reversible operational knob, and nothing ties the two copies together.
- Pre-existing and unchanged: `maxBytes` = `256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:16. Row 11 confirms the 4 MiB log override is gone.

Open items still outstanding: #1338 is open (its code half is met at c248703b0). The Task step 8 retirement was not taken (#1802). #1800 is open but no longer gates this brief's witness, because the Linux container clears it.

VERIFY: BLOCKED — all 15 rows pass by hand at `70deba75a577`, and the Linux execution witness proves 13 of 15. Row 10's witness fails on the check-definition defect, and row 12 passes only vacuously on merged main. Both are tracked on medici-finance/assay#1927, which is still OPEN. Status stays implemented.
### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-07

Run at 2026-10-07 12:05–12:20 UTC against merged main `75b271df99956b6842d21a4794789af249810797` (matched against the forge's refs/heads/main by ls-remote), in a detached worktree that was clean before and after. Host: darwin/arm64, go1.27.1, git 2.56.0. The runner is not the implementer. Implementing change: #1803 (squash c248703b0). `gate: model`, all four risk answers `no`. Status stays `implemented`. The previous record (`blocked` at `70deba75a577` on #1927) went stale because declared inputs changed.

Why this re-run: since `70deba75a577` the deskevidence command (the outcome-record writer now runs the verifier-evidence admission and opens a held draft change, #2268, #2239; concurrency test tightened, #2174), the verifyloop command (attestation and durable push, #2298, #2236) and statusgen (verifyrun, coverage, lint memo, #2304, #2312) changed. The deskkit verify-outcomes reader, statusgen's verify-outcomes reader and the outcomes-split command are byte-identical to the previous run. This brief's text is unchanged, including row 10's command cell.


**Execution witness (darwin host).** Command: `statusgen verifyrun --brief docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md --timeout 300s` with the pinned desk-tools statusgen v1.0.32 called directly, then `statusgen verifyrun --check` on the same brief. Result: `1 pass, 1 fail, 13 could-not-run/missing (of 15 Verify rows)`, exit 2. Row 8 passes. Rows 1–7, 9 and 11–15 are check:ci rows and record could-not-run on this host because it has no network-off sandbox (#1800). No Linux container witness was run this time: the previous one needed the roster mounted, which this pass does not do. Row 10 fails with exit 2 because the witness still takes the first code span in the command cell, `--outcome-record`, as the command, since the cell opens with prose. This is the check-definition defect on #1927, which is still OPEN, so the blocker reproduces at `75b271df9995`.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible; the literals and their line numbers are unchanged at `75b271df9995`; the deskevidence changes since the last run add no literal in this brief's scope):

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:111, mirrored at statusgen/verifyoutcomes.go:156. The brief pins "first 12 hex digits". A path collision needs the same brief, the same second and a 48-bit match, and the writer refuses rather than overwrites.
- RISK-VALUE: DERIVED — `outcomeStreamRe` = `^[a-z0-9][a-z0-9-]*$` and `outcomeNumRe` = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:54-55 and statusgen/verifyoutcomes.go:111-112. These are the brief's own patterns verbatim. Neither admits `/` or `.`, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:164 and statusgen/verifyoutcomes.go:200. It is lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order.
- RISK-VALUE: NAMED, NOT DERIVED — `MaxClockSkew` = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:277, hand-copied as `maxClockSkew` at statusgen/verifyoutcomes.go:297. It comes from the #1803 security review, not from the brief. No source derives it. It is a reversible operational knob, and nothing ties the two copies together.
- Pre-existing and unchanged: `maxBytes` = `256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:16. Row 11 confirms the 4 MiB log override is gone.

Open items still outstanding: #1927 (check-definition, OPEN), #1800 (darwin witness, OPEN), #1281 (OPEN), #1338 is open (its code half is met at c248703b0), and the Task step 8 retirement was not taken (#1802; the log, the merge=union line and the union test are still present).

VERIFY: BLOCKED — all 15 rows pass by hand at `75b271df9995`. The execution witness still records row 10 as fail exit 2 on the check-definition defect, and row 12 passes only vacuously on merged main. Both are tracked on medici-finance/assay#1927, which is still OPEN. Status stays implemented.

Blocker re-confirmed and attached: https://github.com/medici-finance/assay/issues/1927#issuecomment-6037851838. That comment records the NAMED, NOT DERIVED value MaxClockSkew (5 minutes, at tools/desk/internal/deskkit/verifyoutcomes.go:277).


### Non-implementer verifier re-run — 2026-10-11 claude-opus-5-5

Run at 2026-10-11 10:14–10:25 UTC against merged main `251e9473928e6e8c8c5ffbd331833900331043f1` (matched against the forge's refs/heads/main by ls-remote), in a detached worktree that was clean before the run. Host: darwin/arm64, go1.27.1, git 2.56.0. The runner is not the implementer. Implementing change: #1803 (squash c248703b0). `gate: model`, all four risk answers `no`. Status stays `implemented`. Pre-work admission: `deskdispatch --check-verifier` exit 0. Verification-Attestation: run 42759b24f3ad7389c92fc65940354d550631ab5bfd3c2c72f58e416f3bb8d485, source 251e9473928e, brief sha256 8644a1ab2e559494621f1fb793cb3fec3b0e3a66647a118c7a321d7b9cfdf2c8, plan sha256 12756243c9375e93b900d437a321e31b356c59d3b7d240e86fefac259ba3798e, model claude-opus-5-5, tier any, receipt medici-finance/assay#2571. Test output files went to a scratch TMPDIR outside the worktree.

Why this re-run: since `75b271df9995` the deskevidence command (mint and forge resolution before pre-work admission, #2476; write-boundary self-proof seams, #2457; the verify flip verb, #2095), the verifyloop command and the deskkit verify-outcomes file (the derived wake-receipt writer, #2410, which moved the receipt parsing patterns into deskkit and adds 225 lines after the reader) and statusgen's load file (#2374) changed. The reader, the record-name function, the split command and this brief's Verify table are unchanged in substance.


**Execution witness (darwin host).** Command: `statusgen verifyrun --brief docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md --timeout 300s` with the house statusgen v1.0.37, run from the worktree root with a scratch TMPDIR. Its table follows.

Verification-Attestation: medici-finance/assay#2571 run=42759b24f3ad7389c92fc65940354d550631ab5bfd3c2c72f58e416f3bb8d485 source=251e9473928e6e8c8c5ffbd331833900331043f1 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=any

**verifyrun --check summary** (same host, same table): `1 pass, 1 fail, 13 could-not-run/missing (of 15 Verify rows)`, exit 2. Row 8 passes. Rows 1–7, 9 and 11–15 are check:ci rows and record could-not-run because this darwin host has no network-off sandbox (`unshare --net` is Linux-only; #1800); each of them was run by hand above and passed. Row 10 fails with exit 2 because the witness still takes the first code span in the command cell, `--outcome-record`, as the command, since the cell opens with prose: the check-definition defect on #1927, which is still OPEN. Row 12's literal command passes only vacuously on merged main (#1281, #1927). The witness Runner cells read `+dirty` because the worktree carried this Evidence section when the witness ran; no file outside the Evidence section was changed. No Linux container witness was run in this pass.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible; enumerated over the implementing diff c248703b0 plus the Deliverables; the deskkit line numbers moved by one since `75b271df9995` because #2410 added one import; #2410's additions to the reader file (the moved receipt parsing patterns and the derived receipt writer) add no numeric literal in this brief's scope):

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:156. The brief pins "first 12 hex digits". A path collision needs the same brief, the same second and a 48-bit match, and the writer refuses rather than overwrites.
- RISK-VALUE: DERIVED — `outcomeStreamRe` = `^[a-z0-9][a-z0-9-]*$` and `outcomeNumRe` = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:111-112. These are the brief's own patterns verbatim. Neither admits `/` or `.`, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:200. It is lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order.
- RISK-VALUE: NAMED, NOT DERIVED — `MaxClockSkew` = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as `maxClockSkew` at statusgen/verifyoutcomes.go:297. It comes from the #1803 security review, not from the brief. No source derives it. It is a reversible operational knob, and nothing ties the two copies together.
- Pre-existing and unchanged: `maxBytes` = `256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:16. Row 11 confirms the 4 MiB log override is gone.

Open items still outstanding: #1927 (check-definition, OPEN), #1800 (darwin witness, OPEN), #1281 (OPEN), #1338 is open (its code half is met at c248703b0), and the Task step 8 retirement was not taken (#1802, OPEN; the log, the merge=union line and the union test are still present).

VERIFY: BLOCKED — HELD, not advanced: the execution witness proves 1 of 15 on this host (13 check:ci rows could-not-run, #1800), row 10's witness fails on the check-definition defect and row 12 passes only vacuously on merged main, both on medici-finance/assay#1927 (OPEN). By hand, all 15 rows pass at `251e9473928e`. Status stays implemented.

### Non-implementer verifier re-run — 2026-10-15 claude-opus-5-5

Rows run 2026-10-15 03:50–03:54 UTC; this Evidence written 03:55 UTC. Merged main `8efe5579d925` (full sha 8efe5579d9253813835db650d45180eea76cf33e, equal to the forge's refs/heads/main by ls-remote), detached worktree, clean before and after every row. Host darwin/arm64, go1.27.2, git 2.56.0. The runner is not the implementer. Implementing change: medici-finance/assay#1803 (squash c248703b0bab). `gate: model`, all four risk answers `no`. Pre-work admission: `deskdispatch --check-verifier` exit 0. Each row ran as its own invocation with HOME, config dir, GOCACHE and TMPDIR pointed at a scratch directory outside the worktree, GOPROXY=off, KUBECONFIG=/dev/null.

Why this re-run: since the 2026-10-11 run at `251e9473928e`, the deskkit and statusgen reader files, the outcome-record writer and the verifyloop brief scan changed again (#2700 binds outcome receipts to landed Evidence; #2717 adds join keys and a required failure receipt; #2552 touched statusgen's reader file). This brief's Verify table is unchanged.


No execution witness (`statusgen verifyrun`) was run in this pass: its check:ci rows need a Linux network-off sandbox that this darwin host lacks.

Observation (not a row result): the largest record is now 113921 bytes (composability/01, 2026-10-14), almost all of it the `inputs` field that receipt rule (a) requires. That is about 43% of the general 256 KiB write cap that Task step 4 relies on, so "a single outcome is nowhere near" the cap no longer holds by a wide margin.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible by edit and redeploy. Enumerated over the implementing diff c248703b0bab, non-test Go, plus the Deliverables, with line numbers re-read at 8efe5579d925. Ranked first are the three naming values, because committed record file names bake them in and a change means re-naming every committed record):

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:155. The brief pins "first 12 hex digits". A path collision needs the same brief, the same second and a 48-bit digest match, and the writer refuses rather than overwrites; 323 of 323 committed names reproduce from their bytes.
- RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$` and outcomeNumRe = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:110-111. These are the brief's own patterns verbatim; neither admits a slash or a dot, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:199. Lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: DERIVED — blocker reference patterns (bare `#N`, `owner/repo#N`, forge URL whose path is issues, pull or actions/runs followed by a number) @ tools/desk/internal/deskkit/verifywake.go:589-591. They admit exactly the three reference shapes Task step 3(b) lists and nothing else.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as maxClockSkew at statusgen/verifyoutcomes.go:296. It comes from the #1803 security review, not from the brief, and no source derives it. It is a reversible operational knob; nothing ties the two copies together.
- Ranked last, reversible, no derivation needed: evidence side-branch digest prefix `dig[:8]` @ tools/desk/cmd/deskevidence/outcomerecord.go:351; pre-existing general cap `maxBytes = 256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:16 (row 11 confirms the 4 MiB log override is gone; see the size observation above).

Task step 8 retirement not taken at this sha: the legacy log, the merge=union attribute line and the union test are still present.

Verification-Attestation: medici-finance/assay#3004 run=6346c870c7ff28597b6141c043ee88d6883836806666ee51cd08277bc9548e77 source=8efe5579d9253813835db650d45180eea76cf33e brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=any

**VERIFY: BLOCKED** — 14 of 15 rows pass at `8efe5579d925`; row 10 could-not-check (offline envelope, and its literal sibling-pair condition is historical); row 12's literal command corroborates nothing on merged main and passes only when dereferenced at the implementing commit. Status stays implemented.

### Non-implementer verifier re-run — 2026-10-20 claude-opus-5-5

Rows run by hand 2026-10-20 04:07–04:09 UTC; this Evidence written 04:15 UTC. Merged main `b73d90d774fc` (full sha b73d90d774fca8aec8974ef410da63ebcb10eece, equal to the forge's refs/heads/main by ls-remote), detached worktree, clean before every row; only this brief is modified after. Host darwin/arm64, go1.27.2, git 2.56.0, each row its own invocation with TMPDIR pointed at a scratch directory outside the worktree and KUBECONFIG=/dev/null. Row 10 alone used read-only forge calls under the verifier identity. The runner is not the implementer. Implementing change: medici-finance/assay#1803 (squash c248703b0bab). `gate: model`, all four risk answers `no`. Pre-work admission: `deskdispatch --check-verifier` exit 0 before the rows, before the witness and after it. Why this re-run: rows 10 and 12 were re-written on 2026-10-19 (medici-finance/assay#3165, cb931e896) after the 2026-10-15 re-run at 8efe5579d925. Row 12 is now pinned to the delivery snapshot, and row 10 now refuses an unset `SIBLING_PR`. Neither amended row had been run by hand.


Execution witness, per the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker): `statusgen verifyrun --sandbox container-netns`, non-dry, ran over a clone of this worktree at source b73d90d774fca8aec8974ef410da63ebcb10eece. The runner was a local docker container: image assay-verify:go1.27 (id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie@sha256:47667934874913a449b96faa7ef4777fa285d9ec29126ee80ed61c45b7cccf0e, git 2.47), `--network none`, sandbox=container-netns, the engine's default seccomp profile. Admission: Verification-Attestation medici-finance/assay#3616. The witness table that verifyrun wrote follows unchanged.


Witness result: 14 pass, 0 fail, 1 could-not-run of 15. Row 10 records exit 127 because the witness run did not export `SIBLING_PR`, so the row's own `${SIBLING_PR:?}` guard stopped it before any forge client was looked up: the recorded output hash `sha256:9ba14d0452f2` is that of the guard's message (`bash: line 1: SIBLING_PR: export SIBLING_PR first` plus a newline), not of a missing `gh`. Exported, the row would still need a forge client and network, which this container lacks. Its assertion is a live forge read and was exercised by hand on the host, above, with `SIBLING_PR=3339`. Substance: this block's by-hand rows, which reproduce the 14 by-hand passes of the 2026-10-15 re-run at 8efe5579d925 (source 8efe5579d9253813835db650d45180eea76cf33e) and close its row 10 and row 12 gaps on the amended rows.

Observation (not a row result): the largest outcome record is now 177588 bytes (desk-tools/23, 2026-10-19), about 68% of the general 256 KiB write cap that Task step 4 relies on, up from 43% on 2026-10-15.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible by edit and redeploy. Enumerated over the implementing diff c248703b0bab, non-test Go, plus the Deliverables, with line numbers re-read at b73d90d774fc):

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:155. The brief pins "first 12 hex digits". A collision needs the same brief, the same second and a 48-bit digest match, and the writer refuses rather than overwrites; 373 of 373 committed names reproduce from their bytes.
- RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$` and outcomeNumRe = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:110-111. These are the brief's own patterns verbatim; neither admits a slash or a dot, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:199. Lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: DERIVED — blocker reference patterns (bare `#N`, `owner/repo#N`, forge URL whose path is issues, pull or actions/runs followed by a number) @ tools/desk/internal/deskkit/verifywake.go:636-638. They admit exactly the three reference shapes Task step 3(b) lists.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as maxClockSkew at statusgen/verifyoutcomes.go:296. It comes from the #1803 security review, not from the brief, and no source derives it. It is a reversible operational knob; nothing ties the two copies together.
- Ranked last, reversible, no derivation needed: evidence side-branch digest prefix `dig[:8]` @ tools/desk/cmd/deskevidence/outcomerecord.go:375; general cap `maxBytes = 256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:17 (row 11 confirms the 4 MiB log override is gone; see the size observation above).

Task step 8 retirement not taken at this sha: the legacy log, the merge=union attribute line and the union test are still present.

Verification-Attestation: medici-finance/assay#3616 run=1ffdabb4b4126e01bdcc685175b589a31bd2846b92a57c96c7715cb2458737be source=b73d90d774fca8aec8974ef410da63ebcb10eece brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

**VERIFY: PASS** — all 15 rows pass by hand at `b73d90d774fc` with 0 fail, including the amended rows 10 and 12; the container witness passes 14 of 15, and its one could-not-run, row 10, is a live forge read that passed by hand where it can be exercised.

### Non-implementer verifier receipt re-pass — 2026-10-20 claude-opus-5-5

Receipt re-pass at merged main `a477d1dce0c1` (full sha a477d1dce0c1fcd124f29ab9b6fc04557992d2eb), in a detached worktree that was clean before the run; only this brief is modified after. Why this pass: this brief's outcome receipt was owed until a pinned desk-tools release carried the medici-finance/assay#3501 attribution fix (now pinned, v1.0.52), and the receipt cannot be back-derived from the older source because the stream README changed after it (medici-finance/assay#3602). Latest prior Evidence on main: the 2026-10-20 re-run block above, at source b73d90d774fca8aec8974ef410da63ebcb10eece, landed by medici-finance/assay#3625. No file the implementation touched (the deskkit reader and wake files, the statusgen reader and split, the deskevidence command, the verifyloop brief scan) changed between that source and this one. Execution witness, per the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker): `statusgen verifyrun --sandbox container-netns`, non-dry, ran 2026-10-20 13:04–13:05 UTC over a clone of this worktree at source a477d1dce0c1fcd124f29ab9b6fc04557992d2eb. The runner was a local docker container: image assay-verify:go1.27 (id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie@sha256:47667934874913a449b96faa7ef4777fa285d9ec29126ee80ed61c45b7cccf0e, git 2.47), `--network none`, sandbox=container-netns, the engine's default seccomp profile. Pre-work admission: `deskdispatch --check-verifier` exit 0 before the witness and after it; Verification-Attestation medici-finance/assay#3692. The runner is not the implementer (implementing change medici-finance/assay#1803). The witness table that verifyrun wrote follows unchanged.


Witness result: 14 pass, 0 fail, 1 could-not-run of 15. Row 10's precondition was supplied on the host as `SIBLING_PR=3339`, but the witness launcher does not forward host variables into the container, so the row's own `${SIBLING_PR:?}` guard stopped it with exit 127 (output hash `sha256:9ba14d0452f2`, the guard's message); exported, it would still need a forge client and network, which this network-off container lacks by design. This is a witness-environment gap, not a deliverable result. Row 10 was exercised by hand on the host, where its assertion can be exercised: 2026-10-20 13:04 UTC, with `SIBLING_PR=3339` exported, the verbatim row command exited 0 and printed `MERGEABLE` under the verifier identity, read-only. medici-finance/assay#3339 (an outcome-record Evidence PR, opened 2026-10-18 02:12Z, five record files, still open) was open when medici-finance/assay#3525 (an outcome-record Evidence PR opened 2026-10-19 21:42Z) merged at 22:20Z, so the pair qualifies; with `SIBLING_PR` unset the command exits 127 under bash, naming the variable. Under the substance-over-environment ruling and the driver's class ruling that rows passing by hand close verified (both recorded on the private house tracker), that by-hand pass counts for row 10.

Substance: the by-hand rows of the 2026-10-20 block above (rows run 04:07–04:09 UTC at source b73d90d774fca8aec8974ef410da63ebcb10eece, 15 of 15 pass, 0 fail, landed by medici-finance/assay#3625), reproduced here by the container witness on 14 rows and by the row 10 by-hand read above.

RISK-VALUE: the enumeration and verdicts of the block above stand unchanged; every literal was re-read at a477d1dce0c1 at the same file and line (digest truncation 12 hex at tools/desk/internal/deskkit/verifyoutcomes.go:112 and statusgen/verifyoutcomes.go:155; the stream and number patterns at lines 55-56 and 110-111; the ts layout at 165 and 199; the blocker reference patterns at tools/desk/internal/deskkit/verifywake.go:636-638; MaxClockSkew `5 * time.Minute` at verifyoutcomes.go:278 and 296, still NAMED, NOT DERIVED; maxBytes 256 KiB at tools/desk/cmd/deskevidence/deskevidence.go:17). Observation (not a row result): the largest outcome record is still 177588 bytes (desk-tools/23), about 68% of the general cap; 390 record files are committed and the legacy log still has 96 lines, so Task step 8 retirement is not taken at this sha.

Verification-Attestation: medici-finance/assay#3692 run=f29b817fbe049716cef7acc379b790d1002407b241122b2d70289a59249b57d5 source=a477d1dce0c1fcd124f29ab9b6fc04557992d2eb brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

**VERIFY: PASS** — every Verify row passes with 0 fail at `a477d1dce0c1`: the container witness passes 14 of 15, and its one could-not-run, row 10, is a live forge read that passed by hand with `SIBLING_PR=3339` where it can be exercised.

### Non-implementer verifier re-run — 2026-10-21 claude-opus-5-5

Merged main `48532629922d` (full sha 48532629922d99cb26077c8baa2ea901af811110), detached worktree, clean before the rows; only this brief's Evidence section is modified after. The runner is not the implementer (implementing change medici-finance/assay#1803, squash c248703b0bab). `gate: model`, all four risk answers `no`. Pre-work admission: `deskdispatch --check-verifier` exit 0 before the rows and again after this Evidence was written.

Rows 1–9 and 11–15 ran 2026-10-21 20:04–20:06 UTC network-off in a local docker container: image assay-verify:go1.27-py (id sha256:9951b77a257f), `--network none`, GOPROXY=off, GOTOOLCHAIN=local, go1.27.2 linux/arm64, git 2.47.3, the roster mounted read-only, the Go module cache mounted read-only. The tree was a full-history clone of this worktree at the source sha with its `main` and `origin/main` refs set to that sha; `statusgen` on PATH for row 12 was built from this source inside the container (version dev). Each row ran verbatim as its own bash invocation from the tree root. Disclosure: a first container pass, before the clone's `main` and `origin/main` refs were set (they pointed at an older local main of the checkout base), gave row 9 exit 1 with 26 repo-wide verify-obligation PROBLEMs from a stale merge base and none naming this brief; that pass is an environment artifact and earns nothing, and the whole set was re-run as recorded below. Row 10 (class check +dereference +flow, a live forge read) ran on the host under the verifier identity, read-only, KUBECONFIG=/dev/null.


Result: 15 pass, 0 fail, 0 could-not-check of 15. Rows 1–9 and 11–15 (every check:ci row) earned their result network-off in the container; row 10 is a live forge read by its class and was read on the host.

Observation (not a row result): the largest outcome record is still 177588 bytes (desk-tools/23), about 68% of the general 256 KiB write cap that Task step 4 relies on. Task step 8 retirement is not taken at this sha: the legacy log (96 lines), the merge=union attribute line and the union test are still present.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible by edit and redeploy). Enumerated over the implementing diff c248703b0bab, non-test Go, plus the Deliverables; every literal re-read at 48532629922d at the same file and line as the 2026-10-20 blocks:

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:155. The brief pins "first 12 hex digits"; a collision needs the same brief, the same second and a 48-bit digest match, and the writer refuses rather than overwrites; 399 of 399 committed names reproduce from their bytes.
- RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$` and outcomeNumRe = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:110-111. The brief's own patterns verbatim; neither admits a slash or a dot, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:199. Lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: DERIVED — blocker reference patterns (bare `#N`, `owner/repo#N`, forge URL whose path is issues, pull or actions/runs followed by a number) @ tools/desk/internal/deskkit/verifywake.go:636-638. They admit exactly the three reference shapes Task step 3(b) lists.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as maxClockSkew at statusgen/verifyoutcomes.go:296. It comes from the #1803 security review, not from the brief, and no source derives it; a reversible operational knob, and nothing ties the two copies together.
- Ranked last, reversible, no derivation needed: evidence side-branch digest prefix `dig[:8]` @ tools/desk/cmd/deskevidence/outcomerecord.go:375; general cap `maxBytes = 256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:17 (row 11 confirms the 4 MiB log override is gone).

Verification-Attestation: medici-finance/assay#3951 run=14137e4ad390095f4c35c6651a10ebf4782b478635d08ba5d943abd12ed0e0e9 source=48532629922d99cb26077c8baa2ea901af811110 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

**VERIFY: PASS** — 15 of 15 rows pass with 0 fail and 0 could-not-check at `48532629922d`; every check:ci row ran network-off, and row 10 read MERGEABLE on the qualifying pair medici-finance/assay#3816 after medici-finance/assay#3184.

### Non-implementer verifier re-run — 2026-10-22 claude-opus-5-5

Merged main `05dc9fbc88f2` (full sha 05dc9fbc88f2b1b23cd78bebc8634c564327eca4, equal to forge main when read 2026-10-22 03:13 UTC), detached worktree, clean before the rows; only this brief's Evidence section is modified after. The runner is not the implementer (implementing change medici-finance/assay#1803, squash c248703b0bab). `gate: model`, all four risk answers `no`. Pre-work admission: `deskdispatch --check-verifier` exit 0 before the rows and again after this Evidence was written, same binding both times.

The execution witness below is the write-mode `statusgen verifyrun` output from the admitted home, exactly as the tool wrote it. It passes row 8 and records the other 14 rows as could-not-run: the 13 check:ci rows because this host is darwin and has no `unshare --net`, and row 10 because `SIBLING_PR` was not exported in the witness environment.

Verification-Attestation: medici-finance/assay#4043 run=52dce6ac637821a9e76104852e4e26297b9a66a7e205043ec4c1ef45daa56107 source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Hand runs, prose only (no second table). Rows 1–7, 9 and 11–15 (every check:ci row) were re-run verbatim on 2026-10-22 between 03:18 and 03:19 UTC in a local docker container: image assay-verify:go1.27-py (id sha256:9951b77a257f), `--network none` (only the loopback and a down tunnel interface present), GOPROXY=off, GOTOOLCHAIN=local, go1.27.2 linux/arm64, git 2.47.3, the Go module cache and the roster mounted read-only. The tree was a fresh full-history scratch clone at the source sha with its `main` and `origin/main` refs set to that sha; `statusgen` on PATH for row 12 was built from this source inside the container. Each row ran as its own bash invocation from the tree root, and the clone was clean after the rows. Observed:

- Row 1: exit 0; `--- PASS: TestVerifyOutcomes` printed; 7 subtests pass, 0 fail (records only, legacy log only, both layouts read once, older ts last returns the newer, unreadable file is an error, neither layout is empty, malformed brief refused by RecordName).
- Row 2: exit 0; `--- PASS: TestOutcomeRecords` printed; log only, records only and both subtests pass.
- Row 3: exit 0; `--- PASS: TestOutcomeRecordWrite` printed; 7 subtests pass, 0 fail (RecordName path, identical re-write noop, different bytes refused, unlanded verified closure exits 5, verify-fail not gated, both clock-skew cases).
- Row 4: exit 0; `--- PASS: TestAppendedLogWriteRefused` printed; the legacy-log subtest (exits 5 naming #882) and the planted second-log subtest both pass.
- Row 5: exit 0; `--- PASS: TestVerifyOutcomesSingleReader` printed by both the deskkit and the statusgen module.
- Row 6: exit 0; `--- PASS: TestOutcomeRecordsConcurrentLandingsMergeable` printed; the per-file subtest (B stays mergeable with no merge driver) and the shared-log negative control both pass.
- Row 7: exit 0; `--- PASS: TestOutcomesSplit` printed; 3 subtests pass (bytes equal the line plus newline, a second run writes nothing, the check names a deleted record).
- Row 9: exit 0; `LINT: PASS`; no line names verify-outcomes as a stream without a README. Lines for this brief are NOTICEs only (risk-files cross-read, row 8 and row 9 portability, outcome-absent).
- Row 11: exit 0; no matches.
- Row 12: exit 0; `summary: 13 corroborated, 0 disproved, 7 unchecked, 0 brief(s) claiming nothing`. The 7 UNCHECKED entries are the brief's out-of-scope routes and stay review obligations.
- Row 13: exit 0; `--- PASS: TestReceiptInputsCoverDeliverables` printed; 5 subtests pass, including the directory-entry subtest and the brief-at-the-record's-sha subtest.
- Row 14: exit 0; `--- PASS: TestReceiptBlockerRef` printed; 4 subtests pass (free text, action sentence and empty value exit 5; the three reference shapes pass; an absent number exits 5; a forge read error exits 6).
- Row 15: exit 0; `--- PASS: TestReceiptBriefHashAsLanded` printed; 5 subtests pass, including both exit 6 branch-copy subtests and the reader-side as-landed hash subtest.

Row 10 (class check +dereference +flow, a live forge read) was re-run verbatim under bash on the host from the scratch clone, read-only, KUBECONFIG=/dev/null, with SIBLING_PR=3816: exit 0, `MERGEABLE` (read 2026-10-22 03:18 UTC). The qualifying pair was read from the forge the same minute: medici-finance/assay#3816 (verifier-App Evidence PR, opened 2026-10-21 00:38Z, four outcome record files, still open) was open when medici-finance/assay#3184 (verifier-App Evidence PR, two outcome record files) merged at 2026-10-21 16:24Z. With SIBLING_PR unset the same command exits 127 naming the variable.

Result: 15 pass, 0 fail, 0 could-not-check of 15. Row 8 rests on the witness; rows 1–7, 9 and 11–15 rest on the network-off container hand runs; row 10 rests on the host hand run.

Observation (not a row result): the legacy log has 96 lines and there are 399 record files in 21 stream directories; every record file name ends in the first 12 hex of its own SHA-256, 399 of 399. The largest record is 177588 bytes (desk-tools/23), about 68% of the general 256 KiB cap. Task step 8 retirement is not taken at this sha: the log, the merge=union attribute line and the union test are still present.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible by edit and redeploy). Enumerated over the implementing diff c248703b0bab, non-test Go, plus the Deliverables; every literal re-read at 05dc9fbc88f2 at the same file and line as the 2026-10-21 block, and none of the files holding them changed between 48532629922d and 05dc9fbc88f2:

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:155. The brief pins "first 12 hex digits"; a collision needs the same brief, the same second and a 48-bit digest match, and the writer refuses rather than overwrites; 399 of 399 committed names reproduce from their bytes.
- RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$` and outcomeNumRe = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:110-111. The brief's own patterns verbatim; neither admits a slash or a dot, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:199. Lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: DERIVED — blocker reference patterns (bare `#N`, `owner/repo#N`, forge URL whose path is issues, pull or actions/runs followed by a number) @ tools/desk/internal/deskkit/verifywake.go:636-638. They admit exactly the three reference shapes Task step 3(b) lists.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as maxClockSkew at statusgen/verifyoutcomes.go:296. It comes from the #1803 security review, not from the brief, and no source derives it; a reversible operational knob, and nothing ties the two copies together.
- Ranked last, reversible, no derivation needed: evidence side-branch digest prefix `dig[:8]` @ tools/desk/cmd/deskevidence/outcomerecord.go:375; general cap `maxBytes = 256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:17 (row 11 confirms the 4 MiB log override is gone).

**VERIFY: PASS** — 15 of 15 rows pass with 0 fail and 0 could-not-check at `05dc9fbc88f2`; every check:ci row ran network-off, and row 10 read MERGEABLE on the qualifying pair medici-finance/assay#3816 after medici-finance/assay#3184.

### Addendum: witness re-pass and corrected tally — 2026-10-22 claude-opus-5-5

This addendum supersedes the tally and the `**VERIFY: PASS**` line of the 2026-10-22 block directly above. That block counted rows 1–7, 9 and 11–15 as passed on prose hand runs, while its own `statusgen verifyrun` witness records them could-not-run. A prose hand run is not an execution witness, so those rows earn nothing here; the hand-run prose above stays as a supplemental diagnostic only. Source is unchanged: merged main `05dc9fbc88f2` (full sha 05dc9fbc88f2b1b23cd78bebc8634c564327eca4), same admitted detached home, only this Evidence section modified. Pre-work admission: `deskdispatch --check-verifier` exit 0 before this re-pass and again after this addendum was written, same binding both times.

Container-netns attempt for the 13 check:ci rows (rows 1–7, 9 and 11–15). On 2026-10-22 at 03:41 UTC a linux/arm64 `statusgen` built from the pinned v1.0.54 tag (source 0f6d392aad13) ran `statusgen verifyrun --brief docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md --root <admitted home> --sandbox container-netns` inside `docker run --rm --network none` (image assay-verify:go1.27-py, id sha256:9951b77a257f; only `lo` and a down `tunl0` present; module proxy off; the admitted home mounted, its git directory and the role configuration mounted read-only; linux `deskdispatch` and `desktoken` built from the same tag on PATH). The run exited 2 before any row: `statusgen verifyrun: pre-work verifier admission failed; no Verify rows executed: exit status 6`, cause `cannot read verifier attestation target: GET /repos/medici-finance/assay/issues/4043 failed: ... connect: network is unreachable`. Admission re-reads the dispatcher-owned attestation issue from the forge on every write-mode run, and a `--network none` container cannot reach the forge, so in an admitted verifier home the container-netns mode refuses at admission, and the tool wrote no witness rows. The latest tool-written witness for those 13 rows therefore stays the could-not-run rows of the 2026-10-22 table above (sandbox=unshare, darwin host). The `--in-container` route was not attempted: its harness container is not a `--network none` container, so the inner run keeps the `unshare` wrapper that the engine's default seccomp profile denies (the gap the container-netns mode exists for), and `--sandbox=container-netns` is refused with `--in-container`. The missing capability is the one medici-finance/assay#3216 names: a Linux runner with a working `unshare --net` for an admitted verifier.

Row 10 host witness. Row 10 is class `check`, not check:ci, and its own Precondition takes `SIBLING_PR` as an exported input, so it was witnessed on the host by write-mode `statusgen verifyrun` (pinned v1.0.54) from the admitted home with `SIBLING_PR=3816` exported and a read-only verifier forge token. The qualifying pair was re-read from the forge at 03:42 UTC: medici-finance/assay#3816 (verifier-App Evidence PR, opened 2026-10-21 00:38Z, four outcome record files) is still open, and medici-finance/assay#3184 (verifier-App Evidence PR, two outcome record files) merged at 2026-10-21 16:24Z while it was open. The same host run cannot sandbox the check:ci rows on darwin, so it records them could-not-run again; row 8 runs again. The table below is that run's output, exactly as the tool wrote it.

Verification-Attestation: medici-finance/assay#4043 run=52dce6ac637821a9e76104852e4e26297b9a66a7e205043ec4c1ef45daa56107 source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Result, by the latest tool-written witness for each row: 2 pass, 0 fail, 13 could-not-run of 15. Row 8 rests on the witness table directly above (pass exit=0). Row 10 rests on the same table (pass exit=0, `MERGEABLE` on the qualifying pair medici-finance/assay#3816 after medici-finance/assay#3184). Rows 1–7, 9 and 11–15, the 13 check:ci rows, rest on no admissible witness: each one's latest witness is could-not-run (sandbox=unshare, darwin host), and the container-netns run that could have witnessed them refused at admission as recorded above. No row in this tally rests on a hand run, so no hand-run table is added; the hand-run prose in the 2026-10-22 block earns no row.

Blockers for the 13 check:ci rows, with the needed capability: an admitted verifier run with a network-off sandbox. Either a Linux runner whose `unshare --net` works (medici-finance/assay#3216, and the darwin host gap in medici-finance/assay#2665), or a container-netns route whose pre-work admission does not need the forge from inside the `--network none` container (medici-finance/assay#2665 records the same admission dependency). The next actor is the desk, which routes the runner capability. No sandbox was relaxed and no admission was bypassed: a witness from an unadmitted clone would not carry this run's attestation.

RISK-VALUE: the enumeration and verdicts of the 2026-10-22 block above stand unchanged at 05dc9fbc88f2 (four DERIVED entries; two ranked last and reversible). MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied at statusgen/verifyoutcomes.go:296, stays RISK-VALUE: NAMED, NOT DERIVED, with its question filed as #4128.

**VERIFY: BLOCKED** — 2 pass (rows 8 and 10), 0 fail, 13 could-not-run (rows 1–7, 9 and 11–15) at `05dc9fbc88f2`; the check:ci rows need an admitted network-off runner (medici-finance/assay#3216). This supersedes the PASS tally of the 2026-10-22 block above.
### Non-implementer verifier re-run — 2026-10-27 claude-opus-5-5

Source `dda6c8c67d3b` (full sha dda6c8c67d3bbdb185c16428609e6e11678ca63a), admitted detached home, clean before the rows and through every bracket (the rows ran read-only; the witnesses below were written outside the home). The runner is not the implementer (implementing change medici-finance/assay#1803, squash c248703b0bab, first parent b7899516cb45). `gate: model`, all four risk answers `no`. Pre-work admission: `deskdispatch --check-verifier` exit 0 before the rows and again after them, same binding (Verification-Attestation run 0c21bab63279…, brief sha256 0499ec2abde9…). Tool release v1.0.63 throughout.

Fail-first: no Verify row's text matches the tool's risk-bearing selector (`risk-bearing`, `live`, `mutating`, `end-to-end`), so `statusgen verifyrun --fail-first` selects zero rows and no fail-first witness is owed for this brief.

Lanes. The 13 check:ci rows (1–7, 9 and 11–15) ran in the container lane under the admission bracket: `--open-bracket` on the host, then `statusgen verifyrun --sandbox=container-netns` inside `docker run --rm --network none` on the release-pinned runner image `ghcr.io/medici-finance/verify-runner:v1.0.63@sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8` (digest read from the v1.0.63 release asset `verify-runner-image.txt`, whose sha256 matches the release `checksums.txt`), then `--close-bracket` on the host and `--bracket-digest`. Inside the container: non-root user, the home, its git directory and the Go module cache mounted read-only, module proxy off, toolchain local, a container-local build cache, and only the witness directory writable. Rows 8 and 10 are not check:ci (`check +dereference`, and `check +dereference +flow` with an exported input), so they ran on the host from the same admitted home with `statusgen verifyrun --rows <n> --dry-run`, stdout captured verbatim.

Container bracket 1 (rows 1–7, 9 and 11–15). Twelve rows pass. Row 9 fails exit=5: the container HOME held no roster file, and `statusgen --lint` refuses configuration without one. A read-only diagnostic re-run in the same image printed `assay-config: REFUSED — no roster configured: /tmp/h/.config/assay/roster.env does not exist.` and `LINT: REFUSED configuration; trust-dependent checks could-not-check`. That is an environment omission of this run, not a defect at source: the same lint built at this source on the host with a roster copy prints `LINT: PASS` and no line naming `verify-outcomes` as a stream without a README. `--bracket-digest`: verdict=match.

Tree-Digest: sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4658 run=0c21bab632791dbc849e0ba96c25ff04efb1c14dc0fc0eebf1963d24dc980515 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=0c21bab632791dbc849e0ba96c25ff04efb1c14dc0fc0eebf1963d24dc980515 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a tree=sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935 witness=sha256:ff3180e02d8103461a73eb5f2225b177fd0aa3b4c641bacc2e4c087a96453df9 opened=2026-10-27T21:29:33Z closed=2026-10-27T21:33:03Z before=receipt after=check-verifier

Container bracket 2 (row 9 only, uncredited attempt, disclosed). A copy of the roster file alone was bind-mounted read-only into the container HOME. Row 9 failed exit=5 again; a diagnostic re-run showed `refusing to load the roster from /tmp/h/.config/assay/roster.env: roster config /tmp/h/.config/assay is owned by uid 0, not by the invoking user (uid 501)`, because the runtime created the parent directory as root. The first `--close-bracket` call for this bracket was refused, nothing appended: `the receipt admits brief docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md, but this run's brief is docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md`. The cause was this runner's working directory: the relative `--brief` resolved outside the home. Re-run from the home with identical arguments, the close succeeded; `--bracket-digest`: verdict=match.

Tree-Digest: sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4658 run=0c21bab632791dbc849e0ba96c25ff04efb1c14dc0fc0eebf1963d24dc980515 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=0c21bab632791dbc849e0ba96c25ff04efb1c14dc0fc0eebf1963d24dc980515 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a tree=sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935 witness=sha256:6a36fcab95521366eb21e6f638477551be42d79ce4fdaa1e3cf880e97ff776c4 opened=2026-10-27T21:35:41Z closed=2026-10-27T21:38:43Z before=receipt after=check-verifier

Container bracket 3 (row 9 only). The container HOME was a scratch directory owned by the invoking user that held only a copy of the roster file. No key, App configuration or token was present. Row 9 passes exit=0. `--bracket-digest`: verdict=match. This is row 9's latest witness.

Tree-Digest: sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4658 run=0c21bab632791dbc849e0ba96c25ff04efb1c14dc0fc0eebf1963d24dc980515 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=0c21bab632791dbc849e0ba96c25ff04efb1c14dc0fc0eebf1963d24dc980515 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a tree=sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935 witness=sha256:2d3764e315b8dd3a2660dddc8892e5b0fb6dd7aae36e7aaefd79c0a4daaef2d5 opened=2026-10-27T21:38:16Z closed=2026-10-27T21:41:38Z before=receipt after=check-verifier

Host row 8. Row 8 first ran under a throwaway HOME that held only a roster copy. `statusgen verifyrun` refused before the row ran: `cannot obtain the verifier GitHub App installation token for medici-finance/assay: cannot mint the verifier App installation token for medici-finance (no App ID for App "verifier-app" ...)`. The verifier run therefore used the runner's normal HOME, with the real module and build caches and the module proxy off. The row is a build plus `outcomes split --check`, not a Go test. Pass, exit=0:

Verification-Attestation: medici-finance/assay#4658 run=0c21bab632791dbc849e0ba96c25ff04efb1c14dc0fc0eebf1963d24dc980515 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Host row 10. The run used `SIBLING_PR=4581` exported. A read-only verifier forge token was scoped to this single `statusgen verifyrun --rows 10` invocation and never exported into the shell. The qualifying pair was read from the forge at 2026-10-27 21:42 UTC. medici-finance/assay#4581 is a verifier-App Evidence PR with one outcome record file, opened 2026-10-27 01:39:58Z and still open. medici-finance/assay#4582 is a verifier-App Evidence PR with one outcome record file, opened 2026-10-27 01:40:10Z and merged at 12:44:02Z while #4581 was open. The pair named in earlier blocks no longer qualifies: medici-finance/assay#3816 is still open, but a commit on 2026-10-27 removed its outcome record files. Pass, exit=0. The output digest `sha256:01d8c08c16a5` is the digest of `MERGEABLE` plus a newline.

Verification-Attestation: medici-finance/assay#4658 run=0c21bab632791dbc849e0ba96c25ff04efb1c14dc0fc0eebf1963d24dc980515 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Result, by the latest tool-written witness for each row: 15 pass, 0 fail, 0 could-not-run of 15. Rows 1–7 and 11–15 rest on container bracket 1. Row 9 rests on container bracket 3; its fail witnesses from brackets 1 and 2 stand above as disclosed attempts. Row 8 rests on the host table, and row 10 on its host table. Every check:ci row ran network-off inside a closed bracket whose digest matched. No row rests on a hand run.

Observation (not a row result): the legacy log is still present with 96 lines. There are 426 record files in 23 stream directories, and the name of each ends in the first 12 hex digits of its own SHA-256 (426 of 426). The largest record is 177588 bytes (desk-tools/23), within the general 256 KiB cap.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible by edit and redeploy). Enumerated over the implementing diff c248703b0bab, non-test Go, plus the Deliverables, with every literal re-read at dda6c8c67d3b. The blocker reference patterns moved to new lines since the 2026-10-22 block; the other literals are at the same file and line:

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:155. The brief pins "first 12 hex digits". A collision needs the same brief, the same second and a 48-bit digest match, and the writer refuses rather than overwrites. All 426 of 426 committed names reproduce from their bytes.
- RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$` and outcomeNumRe = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:110-111. These are the brief's own patterns verbatim. Neither admits a slash or a dot, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:199. It is lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: DERIVED — blocker reference patterns @ tools/desk/internal/deskkit/verifywake.go:648-650. They cover a bare `#N`, an `owner/repo#N`, and a forge URL whose path is issues, pull or actions/runs followed by a number. They admit exactly the three reference shapes Task step 3(b) lists.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as maxClockSkew at statusgen/verifyoutcomes.go:296. It comes from the #1803 security review, not from the brief, and no source derives it. It is a reversible operational knob, nothing ties the two copies together, and its question is filed as #4128.
- Ranked last; reversible and needing no derivation: the evidence side-branch digest prefix `dig[:8]` @ tools/desk/cmd/deskevidence/outcomerecord.go:382, and the general cap `maxBytes = 256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:18. Row 11 confirms the log override is gone.

**VERIFY: PASS** — 15 of 15 rows pass, with 0 fail and 0 could-not-run, at `dda6c8c67d3b`. The 13 check:ci rows ran network-off in the pinned runner image, inside admission brackets that closed with verdict=match. Row 10 read MERGEABLE on the qualifying pair medici-finance/assay#4581 after medici-finance/assay#4582. This supersedes the BLOCKED tally of the 2026-10-22 addendum.
### Non-implementer verifier re-run — 2026-10-29 claude-opus-5-5

Source `4e09db53bd02` (full sha 4e09db53bd02a7c964b7f692fc99063b259a65f7), admitted detached home, clean before the rows and through the bracket (the rows ran read-only; the witnesses below were written outside the home). The runner is not the implementer (implementing change medici-finance/assay#1803, squash c248703b0bab, first parent b7899516cb45). `gate: model`, all four risk answers `no`. Pre-work admission: `deskdispatch --check-verifier` exit 0 before the rows and again after this Evidence edit, same binding (Verification-Attestation run 04425700c99a…, brief sha256 43527e55…). Tool release v1.0.65 throughout.

Fail-first: no Verify row's text matches the tool's risk-bearing selector (`risk-bearing`, `live`, `mutating`, `end-to-end`), so `statusgen verifyrun --fail-first` selects zero rows and no fail-first witness is owed for this brief.

Lanes. All 15 rows went through the container lane under one admission bracket: `--open-bracket` on the host, then `statusgen verifyrun --sandbox=container-netns` inside `docker run --rm --network none` on the release-pinned runner image `ghcr.io/medici-finance/verify-runner:v1.0.65@sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f` (digest read from the v1.0.65 release asset `verify-runner-image.txt`, whose sha256 matches the release `checksums.txt`), then `--close-bracket` on the host and `--bracket-digest`. The image index's linux/amd64 platform ran under emulation on this arm64 host, because the local image store refused the arm64 pull of the same index digest. Inside the container: non-root user (uid 501), the home, its git directory and the Go module cache mounted read-only, module proxy off, checksum database off (the module cache is the pre-verified read-only one), toolchain local, a container-local build cache, a HOME directory owned by the invoking user holding only a roster copy (no key, App configuration or token), and only the witness directory writable. Row 10 needs the forge and could not run network-off (exit 127, no forge client in the image, as expected), so it then ran on the host from the same admitted home with `statusgen verifyrun --rows 10 --dry-run`, stdout captured verbatim.

Container bracket 1 (all 15 rows). Thirteen rows pass, including row 8 (the build plus `outcomes split --check`). Row 9 exits 1 and row 10 cannot run in the network-off lane. `--bracket-digest`: verdict=match.

Tree-Digest: sha256:990acf905c2c34b48c8b0d29617559a6dbe14d82f4b795151a2c65000d52d3dd
Container-Image: sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f
Verification-Attestation: medici-finance/assay#4873 run=04425700c99a0cab2bd917b6cf77751f7aecd43d4074f0de43c9d5262e4858a7 source=4e09db53bd02a7c964b7f692fc99063b259a65f7 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=04425700c99a0cab2bd917b6cf77751f7aecd43d4074f0de43c9d5262e4858a7 source=4e09db53bd02a7c964b7f692fc99063b259a65f7 tree=sha256:990acf905c2c34b48c8b0d29617559a6dbe14d82f4b795151a2c65000d52d3dd witness=sha256:4e971f3e85ed983b56824d47d3a6c3d2770b95386ec206a1bfb1eeeb9e0346c6 opened=2026-10-29T20:14:37Z closed=2026-10-29T20:20:17Z before=receipt after=check-verifier

Row 9 diagnosis (supplemental, labelled, discharges no row). A read-only diagnostic re-run of row 9's lint in the same image and offline envelope, and a second run with the installed statusgen v1.0.65 on the host, both print `LINT: FAIL 1 problem(s)`. The sole PROBLEM is `PROBLEM: desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`. It names another stream's brief, not this one, and no output line names `verify-outcomes` as a stream without a README. A third supplemental run, installed statusgen v1.0.65 on the host with forge corroboration (`statusgen --root . --lint --acceptance-forge`, a read-only verifier forge token scoped to that one command), exits 0 and prints `LINT: PASS`, again with no line naming `verify-outcomes` as a stream without a README. So the row's lint goes red offline only because it cannot check one human authority on desktools-v2/65; the property this brief owns holds. That is a could-not-check of the instrument, tracked as open issue medici-finance/assay#4823 (offline lint reports a could-not-check human authority as a PROBLEM). Per C4 it is neither a pass nor a fail of this brief, so row 9 is held. The row command is unchanged; the forge-corroborated run is a probe, not a substitute.

Host row 10. The run used `SIBLING_PR=4647` exported. No forge token was in the shell or the verifyrun environment; `statusgen verifyrun` minted its own verifier token. The qualifying pair was read from the forge at 2026-10-29 20:24 UTC and re-read at 20:26 UTC. medici-finance/assay#4647 is a verifier-App Evidence PR with one outcome record file, opened 2026-10-27 21:06:06Z and still open. medici-finance/assay#4660 is a verifier-App Evidence PR with an outcome record file, opened 2026-10-27 21:29:10Z and merged at 21:51:58Z while #4647 was open. The pair named in the 2026-10-27 block no longer qualifies: medici-finance/assay#4581 has since merged. Pass, exit=0. The output digest `sha256:01d8c08c16a5` is the digest of `MERGEABLE` plus a newline.

Verification-Attestation: medici-finance/assay#4873 run=04425700c99a0cab2bd917b6cf77751f7aecd43d4074f0de43c9d5262e4858a7 source=4e09db53bd02a7c964b7f692fc99063b259a65f7 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Result, by the latest tool-written witness for each row: 14 pass, 0 fail, 1 held as could-not-check (row 9) of 15. Rows 1–8 and 11–15 rest on container bracket 1, and row 10 on its host table; row 10's exit-127 line in bracket 1 stands above as the disclosed network-off attempt. Row 9's bracket-1 witness reads fail exit=1; by the diagnosis above that exit is the instrument's could-not-check on another brief, not an observed failure of this brief's property. Every row except row 10 ran network-off inside a closed bracket whose digest matched. No row rests on a hand run.

Observation (not a row result): the legacy log is still present with 96 lines. There are 450 record files in 23 stream directories, and the name of each ends in the first 12 hex digits of its own SHA-256 (450 of 450). The largest record is 177588 bytes (desk-tools/23), within the general 256 KiB cap.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible by edit and redeploy). Enumerated over the implementing diff c248703b0bab, non-test Go, plus the Deliverables, with every literal re-read at 4e09db53bd02. Between dda6c8c67d3b and this source the record files gained only sibling-declaration coverage and a blank-line fix in the Evidence merge; no literal below moved or changed:

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:155. The brief pins "first 12 hex digits". A collision needs the same brief, the same second and a 48-bit digest match, and the writer refuses rather than overwrites. All 450 of 450 committed names reproduce from their bytes.
- RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$` and outcomeNumRe = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:110-111. These are the brief's own patterns verbatim. Neither admits a slash or a dot, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:199. It is lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: DERIVED — blocker reference patterns @ tools/desk/internal/deskkit/verifywake.go:648-650. They cover a bare `#N`, an `owner/repo#N`, and a forge URL whose path is issues, pull or actions/runs followed by a number. They admit exactly the three reference shapes Task step 3(b) lists.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as maxClockSkew at statusgen/verifyoutcomes.go:296. It comes from the #1803 security review, not from the brief, and no source derives it. It is a reversible operational knob, nothing ties the two copies together, and its question is filed as #4128.
- Ranked last; reversible and needing no derivation: the evidence side-branch digest prefix `dig[:8]` @ tools/desk/cmd/deskevidence/outcomerecord.go:382, and the general cap `maxBytes = 256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:18. Row 11 confirms the log override is gone.

**VERIFY: BLOCKED** — row 9 held as could-not-check at `4e09db53bd02`: its offline lint is red only on another brief's could-not-check human authority (desktools-v2/65), tracked in medici-finance/assay#4823; with forge corroboration the same lint passes. The other 14 rows pass, 0 fail. Row 10 read MERGEABLE on the qualifying pair medici-finance/assay#4647 after medici-finance/assay#4660. Status stays implemented. This is the latest observation, at newer main than the 2026-10-27 PASS block.
### Non-implementer verifier re-run — 2026-10-30 claude-opus-5-5

Source `40925e8233c8` (full sha 40925e8233c8a63d70682e77ca333e665f1f955e), admitted detached home, clean before the rows and through the bracket (the rows ran read-only; the witnesses below were written outside the home). The runner is not the implementer (implementing change medici-finance/assay#1803, squash c248703b0bab, first parent b7899516cb45). `gate: model`, all four risk answers `no`. Pre-work admission: `deskdispatch --check-verifier` exit 0 before the rows and again after this Evidence edit, same binding (Verification-Attestation run 4fcc4a982979…, brief sha256 c4a26513be82…). Tool release v1.0.66 throughout.

Fail-first: no Verify row's text matches the tool's risk-bearing selector (`risk-bearing`, `live`, `mutating`, `end-to-end`), so `statusgen verifyrun --fail-first` selects zero rows and no fail-first witness is owed for this brief.

Lanes. All 15 rows went through the container lane under one admission bracket: `--open-bracket` on the host, then `statusgen verifyrun --sandbox=container-netns` inside `docker run --rm --network none` on the release-pinned runner image `ghcr.io/medici-finance/verify-runner:v1.0.66@sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175` (digest read from the v1.0.66 release asset `verify-runner-image.txt`, whose sha256 matches the release `checksums.txt`), then `--close-bracket` on the host and `--bracket-digest`. The image index's linux/amd64 platform ran under emulation on this arm64 host. Inside the container: non-root user (uid 501), the home, its git directory and the Go module cache mounted read-only, module proxy off, checksum database off (the module cache is the pre-verified read-only one), toolchain local, a container-local build cache and temp directory, a HOME directory holding only a roster copy (no key, App configuration or token), and only the witness directory writable. No forge token was in any verifyrun environment. Row 10 needs the forge and could not run network-off (exit 127, no forge client in the image, as expected), so it then ran on the host from the same admitted home with `statusgen verifyrun --rows 10 --dry-run`, stdout captured verbatim.

Container bracket 1 (all 15 rows). Thirteen rows pass, including row 8 (the build plus `outcomes split --check`). Row 9 exits 1 and row 10 cannot run in the network-off lane. `--bracket-digest`: verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1.

Tree-Digest: sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465
Container-Image: sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175
Verification-Attestation: medici-finance/assay#4951 run=4fcc4a9829798a0d62cffb94515b8c31a609322c81638483835eba87a4b7dd82 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4fcc4a9829798a0d62cffb94515b8c31a609322c81638483835eba87a4b7dd82 source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465 witness=sha256:95b5447c3236e73dc1d3cf1bcc385f593059e35524c6280799711314829c7ac5 opened=2026-10-30T01:59:49Z closed=2026-10-30T02:03:26Z before=receipt after=check-verifier

Row 9 diagnosis (supplemental, labelled, discharges no row). A read-only diagnostic re-run of row 9's exact build-and-lint in the same image and offline envelope, and a second run with the installed statusgen v1.0.66 on the host, both report exactly one PROBLEM, `PROBLEM: desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required` (host: `LINT: FAIL 1 problem(s)`). It names another stream's brief, not this one, and no output line names `verify-outcomes` as a stream without a README. A third supplemental run, installed statusgen v1.0.66 on the host with forge corroboration (`statusgen --root . --lint --acceptance-forge`, no forge token exported; the tool resolved its own verifier credential), exits 0 and prints `LINT: PASS`, again with no line naming `verify-outcomes` as a stream without a README. So the row's lint is still red offline at this source only because it cannot check one human authority on desktools-v2/65; the property this brief owns holds. That is a could-not-check of the instrument, tracked as open issue medici-finance/assay#4823 (re-read open 2026-10-30). Per C4 it is neither a pass nor a fail of this brief, so row 9 is held. The row command is unchanged; the forge-corroborated run is a probe, not a substitute.

Host row 10. The run used `SIBLING_PR=4647` exported. No forge token was in the shell or the verifyrun environment; `statusgen verifyrun` minted its own verifier token. The qualifying pair was re-read from the forge at 2026-10-30 02:00 UTC. medici-finance/assay#4647 is a verifier-App Evidence PR with one outcome record file, opened 2026-10-27 21:06:06Z and still open. medici-finance/assay#4660 is a verifier-App Evidence PR with an outcome record file, opened 2026-10-27 21:29:10Z and merged at 21:51:58Z while #4647 was open. Pass, exit=0. The output digest `sha256:01d8c08c16a5` is the digest of `MERGEABLE` plus a newline.

Verification-Attestation: medici-finance/assay#4951 run=4fcc4a9829798a0d62cffb94515b8c31a609322c81638483835eba87a4b7dd82 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Result, by the latest tool-written witness for each row: 14 pass, 0 fail, 1 held as could-not-check (row 9) of 15. Rows 1–8 and 11–15 rest on container bracket 1, and row 10 on its host table; row 10's exit-127 line in bracket 1 stands above as the disclosed network-off attempt. Row 9's bracket-1 witness reads fail exit=1; by the diagnosis above that exit is the instrument's could-not-check on another brief, not an observed failure of this brief's property. Every row except row 10 ran network-off inside a closed bracket whose digest matched. No row rests on a hand run.

Observation (not a row result): the legacy log is still present with 96 lines. There are 464 record files in 24 stream directories, and the name of each ends in the first 12 hex digits of its own SHA-256 (464 of 464). The largest record is 177588 bytes (desk-tools/23), within the general 256 KiB cap.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible by edit and redeploy). Enumerated over the implementing diff c248703b0bab, non-test Go, plus the Deliverables, with every literal re-read at 40925e8233c8. Between 4e09db53bd02 and this source the deskkit record and wake files gained directory-digest input keys and per-sibling source commits (other briefs' work); none of the literals below changed value, and the blocker reference patterns moved lines only:

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:155. The brief pins "first 12 hex digits". A collision needs the same brief, the same second and a 48-bit digest match, and the writer refuses rather than overwrites. All 464 of 464 committed names reproduce from their bytes.
- RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$` and outcomeNumRe = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:110-111. These are the brief's own patterns verbatim. Neither admits a slash or a dot, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:199. It is lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: DERIVED — blocker reference patterns @ tools/desk/internal/deskkit/verifywake.go:684-686. They cover a bare `#N`, an `owner/repo#N`, and a forge URL whose path is issues, pull or actions/runs followed by a number. They admit exactly the three reference shapes Task step 3(b) lists.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as maxClockSkew at statusgen/verifyoutcomes.go:296. It comes from the #1803 security review, not from the brief, and no source derives it. It is a reversible operational knob, nothing ties the two copies together, and its question is filed as #4128 (re-read open 2026-10-30).
- Outside this brief's diff, noted for completeness: the sibling source commit length check `len(commit) != 40` @ tools/desk/internal/deskkit/verifyoutcomes.go:575 is the hex length of a full SHA-1 object id, as git names commits in this repository.
- Ranked last; reversible and needing no derivation: the evidence side-branch digest prefix `dig[:8]` @ tools/desk/cmd/deskevidence/outcomerecord.go:382, and the general cap `maxBytes = 256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:18. Row 11 confirms the log override is gone.

**VERIFY: BLOCKED** — row 9 held as could-not-check at `40925e8233c8`: its offline lint is still red only on another brief's could-not-check human authority (desktools-v2/65), tracked in medici-finance/assay#4823; with forge corroboration the same lint passes. The other 14 rows pass, 0 fail. Row 10 read MERGEABLE on the qualifying pair medici-finance/assay#4647 after medici-finance/assay#4660. Status stays implemented. This is the latest observation, at newer main than the earlier 2026-10-29 block.

### Non-implementer verifier re-run — 2026-10-30 claude-opus-5-5

Source `57cef065e37a` (full sha 57cef065e37aa496fa8cac6692b82007df25773e), admitted detached home, clean before the rows and through the bracket (the rows ran read-only; the witnesses below were written outside the home). The runner is not the implementer (implementing change medici-finance/assay#1803, squash c248703b0bab, first parent b7899516cb45). `gate: model`, all four risk answers `no`. Pre-work admission: `deskdispatch --check-verifier` exit 0 before the rows and again after this Evidence edit, same binding (Verification-Attestation run 4e1b7b0901c9…, brief sha256 c4a26513…). Tool release v1.0.66 throughout. This re-run follows an outcome record from the 2026-10-30 run at 40925e8233c8 that was refused at landing because the declared deliverables changed shape between its admitted source and its Evidence commit; that run's rows are not carried forward, and every row below was re-run at this source.

Fail-first: no Verify row's text matches the tool's risk-bearing selector (`risk-bearing`, `live`, `mutating`, `end-to-end`), so no fail-first witness is owed for this brief.

Lanes. All 15 rows went through the container lane under one admission bracket: `--open-bracket` on the host, then `statusgen verifyrun --sandbox=container-netns` inside `docker run --rm --network none` on the release-pinned runner image `ghcr.io/medici-finance/verify-runner:v1.0.66@sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175` (digest from the v1.0.66 release asset `verify-runner-image.txt`), then `--close-bracket` on the host and `--bracket-digest`. The image's linux/amd64 platform ran under emulation on this arm64 host. Inside the container: non-root user, the home, its git directory and the Go module cache mounted read-only, module proxy off, checksum database off, toolchain local, a container-local build cache, a HOME holding only a roster copy (no key, App configuration or token), and only the witness directory writable. Row 10 needs the forge and could not run network-off (exit 127, no forge client in the image, as expected), so it then ran on the host from the same admitted home with `statusgen verifyrun --rows 10`.

Container bracket 1 (all 15 rows). Thirteen rows pass, including row 8 (the build plus `outcomes split --check`). Row 9 exits 1 and row 10 cannot run in the network-off lane. `--bracket-digest`: verdict=match.

Tree-Digest: sha256:7718335ee8f2e6269752df9ce50fbe848a40e142454a94025338394e21247230
Container-Image: sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175
Verification-Attestation: medici-finance/assay#4973 run=4e1b7b0901c9d53d5e08daff72947fbdd1e0690b9d16feee43f925458761675d source=57cef065e37aa496fa8cac6692b82007df25773e brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4e1b7b0901c9d53d5e08daff72947fbdd1e0690b9d16feee43f925458761675d source=57cef065e37aa496fa8cac6692b82007df25773e tree=sha256:7718335ee8f2e6269752df9ce50fbe848a40e142454a94025338394e21247230 witness=sha256:905d3f07a6d519936696c1a7e045226b39abc07d69b93a8f136f767e412103ba opened=2026-10-30T03:41:48Z closed=2026-10-30T03:46:39Z before=receipt after=check-verifier

Row 9 diagnosis (supplemental, labelled, discharges no row). A read-only diagnostic build of the in-tree statusgen at this source, run offline on the host (`statusgen --root . --lint`), prints `LINT: FAIL 1 problem(s)`. The sole PROBLEM is `PROBLEM: desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`. It names another stream's brief, not this one, and no output line names `verify-outcomes` as a stream without a README. The same build with `--acceptance-forge` and no token also stays red, now on `could-not-check: no forge token variable is set` for the same desktools-v2/65 approval. A third supplemental run, installed statusgen v1.0.66 on the host with forge corroboration (`statusgen --root . --lint --acceptance-forge`, a read-only verifier forge token scoped to that one command), exits 0 and prints `LINT: PASS`, again with no line naming `verify-outcomes` as a stream without a README. So the row's lint goes red offline only because it cannot check one human authority on desktools-v2/65; the property this brief owns holds. That is a could-not-check of the instrument, tracked as open issue medici-finance/assay#4823 (re-read open on 2026-10-30). Per C4 it is neither a pass nor a fail of this brief, so row 9 is held. The row command is unchanged; the forge-corroborated run is a probe, not a substitute.

Host row 10. The run used `SIBLING_PR=4647` exported, with no forge token in the shell or the verifyrun environment. The qualifying pair was re-read from the forge on 2026-10-30 with the verifier token: medici-finance/assay#4647 is a verifier-App Evidence PR adding one outcome record file and one brief's Evidence, opened 2026-10-27 21:06:06Z and still open, MERGEABLE; medici-finance/assay#4660 is a verifier-App Evidence PR adding an outcome record file and a different brief's Evidence, opened 2026-10-27 21:29:10Z and merged at 21:51:58Z while #4647 was open.

Verification-Attestation: medici-finance/assay#4973 run=4e1b7b0901c9d53d5e08daff72947fbdd1e0690b9d16feee43f925458761675d source=57cef065e37aa496fa8cac6692b82007df25773e brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Result, by the latest tool-written witness for each row: 14 pass, 0 fail, 1 held as could-not-check (row 9) of 15. Rows 1–8 and 11–15 rest on container bracket 1, and row 10 on its host table; row 10's exit-127 line in bracket 1 stands above as the disclosed network-off attempt. Row 9's bracket-1 witness reads fail exit=1; by the diagnosis above that exit is the instrument's could-not-check on another brief, not an observed failure of this brief's property. Every row except row 10 ran network-off inside a closed bracket whose digest matched. No row rests on a hand run.

Declared deliverables at this source (observation, not a row result). Every literal path in the Context `files:` block resolves on merged main: the deskkit reader and its test, the verifyloop reader, the four deskevidence files and the concurrency test, statusgen's reader, board loader, command dispatch, split command and its test, the register README, both receipt specs, both skills, the desk tools README, the migration note `migrations/0004-v1.0.27-to-v1.0.28-per-file-verify-outcomes.md`, and the retirement-step files (the attributes file, the union test and the legacy log, all still present because Task step 8 has not run). The record glob `docs/streams/verify-outcomes/*/*.json` matches 464 files in 24 stream directories; the name of each ends in the first 12 hex digits of its own SHA-256 (464 of 464). The legacy log still has 96 lines. The largest record is 177588 bytes (desk-tools/23), within the general 256 KiB cap.

RISK-VALUE (the trigger fires on the deskkit security path; no entry is irreversible by edit and redeploy). Enumerated over the implementing diff c248703b0bab, non-test Go, plus the Deliverables, with every literal re-read at 57cef065e37a. Between 4e09db53bd02 and this source the deskkit and deskevidence changes were sibling-declaration and directory-key fixes to receipt scope; no literal below changed value, and only the blocker reference patterns moved line:

- RISK-VALUE: DERIVED — record digest truncation = 12 hex @ tools/desk/internal/deskkit/verifyoutcomes.go:112, mirrored at statusgen/verifyoutcomes.go:155. The brief pins "first 12 hex digits". A collision needs the same brief, the same second and a 48-bit digest match, and the writer refuses rather than overwrites. All 464 of 464 committed names reproduce from their bytes.
- RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$` and outcomeNumRe = `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 and statusgen/verifyoutcomes.go:110-111. These are the brief's own patterns verbatim. Neither admits a slash or a dot, so a record path cannot leave its stream directory.
- RISK-VALUE: DERIVED — ts compaction layout = `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 and statusgen/verifyoutcomes.go:199. It is lossless for second-precision RFC 3339 `Z` timestamps and sorts lexically in time order, as the brief requires.
- RISK-VALUE: DERIVED — blocker reference patterns @ tools/desk/internal/deskkit/verifywake.go:684-686. They cover a bare `#N`, an `owner/repo#N`, and a forge URL whose path is issues, pull or actions/runs followed by a number. They admit exactly the three reference shapes Task step 3(b) lists.
- RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278, hand-copied as maxClockSkew at statusgen/verifyoutcomes.go:296. It comes from the #1803 security review, not from the brief, and no source derives it. It is a reversible operational knob, nothing ties the two copies together, and its question is filed as #4128.
- Ranked last; reversible and needing no derivation: the evidence side-branch digest prefix `dig[:8]` @ tools/desk/cmd/deskevidence/outcomerecord.go:382, and the general cap `maxBytes = 256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:18. Row 11 confirms the log override is gone.

**VERIFY: BLOCKED** — row 9 held as could-not-check at `57cef065e37a`: its offline lint is red only on another brief's could-not-check human authority (desktools-v2/65), tracked in medici-finance/assay#4823; with forge corroboration the same lint passes. The other 14 rows pass, 0 fail. Row 10 read MERGEABLE on the qualifying pair medici-finance/assay#4647 after medici-finance/assay#4660. Status stays implemented. This is the latest observation, at newer main than the 2026-10-29 block.
### Verification — desk-supervision/24, post-merge, non-implementer (container-netns admission bracket)

Home: detached worktree at `0240956217eb1a624609e37d675d2beaf443dfe9` (medici-finance/assay main), clean before and after (0 porcelain/ignored entries). Runner image `ghcr.io/medici-finance/verify-runner:v1.0.85@sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a` (`--network none --read-only`, GOPROXY=off, module cache read-only). Admission `deskdispatch --check-verifier` rc=0 before the rows (2026-11-16T17:55:58Z) and rc=0 after the rows (2026-11-16T18:07:15Z), same binding. `statusgen verifyrun --bracket-digest`: `verdict=match`.

Witness (statusgen verifyrun output, bytes verbatim):

Tree-Digest: sha256:8af1148d8ff5d2e48ca78180e3087720d09cf24e03e6f2af6cdabb464dca75b1
Container-Image: sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6652 run=293303be3ca11d6bf08fad672f85b8536dbb70721fd11fd47fbf67694067934c source=0240956217eb1a624609e37d675d2beaf443dfe9 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=293303be3ca11d6bf08fad672f85b8536dbb70721fd11fd47fbf67694067934c source=0240956217eb1a624609e37d675d2beaf443dfe9 tree=sha256:8af1148d8ff5d2e48ca78180e3087720d09cf24e03e6f2af6cdabb464dca75b1 witness=sha256:03480ad994fa568624178a1ccb71bb1d3584aeed2cfca9d543530f56aacb017c opened=2026-11-16T18:00:55Z closed=2026-11-16T18:07:08Z before=receipt after=check-verifier

Row 10 (class `check`, `gh pr view "${SIBLING_PR:?…}"`): UNRUN — could-not-run exit=127 inside the offline container (no `gh`, `--network none`, and no qualifying `SIBLING_PR` pair supplied). Its Expect needs a live forge read of a sibling PR's mergeability; the dispatch forbids forge reads beyond admission, so no read was made and no acceptance credit is claimed for it.

Fail-first: statusgen's risk-bearing selector (`riskBearingRowRe`, `(?i)\b(risk-bearing|live|mutating|end-to-end)\b`, over Command+Expect) matches row 10 only, through "live" in its Expect. Row 10 cannot run offline at head or at base `b7899516cb45d41286eb37aeeed7df887ea2fb33` (first parent of delivering squash `c248703b0bab5020a6e592d66150a45cee32212d`), so `--fail-first` was not executed; the fail-first witness is owed with row 10. An earlier Evidence block's statement that no row matches the selector does not hold at this source.

RISK-VALUE: DERIVED record digest truncation `[:12]` @ tools/desk/internal/deskkit/verifyoutcomes.go:112 (mirror statusgen/verifyoutcomes.go:155) — brief pins "first 12 hex digits"; writer refuses rather than overwrites on collision; 746/746 record names under docs/streams/verify-outcomes/ reproduce their digest.
RISK-VALUE: DERIVED outcomeStreamRe `^[a-z0-9][a-z0-9-]*$` / outcomeNumRe `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 (mirror statusgen/verifyoutcomes.go:110-111) — brief's patterns verbatim; no slash or dot, so no path traversal.
RISK-VALUE: DERIVED ts layout `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 (mirror statusgen/verifyoutcomes.go:199) — lossless for second-precision UTC RFC3339; sorts lexically by time.
RISK-VALUE: DERIVED blocker-ref shapes `^#([0-9]+)$`, `^([\w.-]+)/([\w.-]+)#([0-9]+)$`, `^https?://[^/]+/([\w.-]+)/([\w.-]+)/(issues|pull|actions/runs)/([0-9]+)(?:[/?#].*)?$` @ tools/desk/internal/deskkit/verifywake.go:751-753 — exactly the three shapes Task 3(b) names.
RISK-VALUE: NAMED-NOT-DERIVED MaxClockSkew `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278 (hand-copied maxClockSkew @ statusgen/verifyoutcomes.go:296) — from the security review, not the brief; reversible knob; question open as medici-finance/assay#4128.
RISK-VALUE: NAMED-NOT-DERIVED maxBytes `256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:20; side-branch digest `dig[:8]` @ tools/desk/cmd/deskevidence/deskevidence.go:892 and outcomerecord.go:416 — reversible, ranked last.

Supplemental (no acceptance credit): legacy docs/streams/verify-outcomes.jsonl still present and .gitattributes:28 still carries `merge=union` (retirement step 8 is conditional, tracked as medici-finance/assay#1802).

Attempts: attempt 1 started=2026-11-16T18:02:16Z finished=2026-11-16T18:05:26Z rows_run=15 disposition=credited (bracket closed, bracket-digest verdict=match, nothing discarded).

**VERIFY: BLOCKED** — rows 1-9 and 11-15 pass (exit 0) under the admitted container bracket; row 10 could not run offline (live forge read of a sibling PR) and its owed fail-first witness is unrun. Not FAIL: no row produced a failing result.
### Verification — desk-supervision/24, post-merge, non-implementer (2026-11-19, source 62a6169dc364)

Home: detached worktree at `62a6169dc364b3d2968b0ab3144c70eac9743778` (medici-finance/assay main), clean before and after (0 porcelain/ignored entries outside this Evidence edit). Runner image `ghcr.io/medici-finance/verify-runner:v1.0.87@sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1` (`--network none --read-only --cap-drop ALL`, GOPROXY=off, module cache read-only, mounts `--mount type=bind,...,readonly`). Admission `deskdispatch --check-verifier` rc=0 (run `6409b2ad6532…`, medici-finance/assay#7101, tier strong). Host statusgen v1.0.87.

Container witness, rows 1-9 and 11-15 (statusgen verifyrun output, bytes verbatim; bracket-digest verdict=match):

Tree-Digest: sha256:7cfc256c7b4590e7e5b1a9f54296a203f927f0f91b9585705d579af019d71098
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7101 run=6409b2ad653230897586607f96255619a23dc60f48427079c4fb84bb7f00d4e5 source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6409b2ad653230897586607f96255619a23dc60f48427079c4fb84bb7f00d4e5 source=62a6169dc364b3d2968b0ab3144c70eac9743778 tree=sha256:7cfc256c7b4590e7e5b1a9f54296a203f927f0f91b9585705d579af019d71098 witness=sha256:095710ac671396f16f754bd32fe1513b83da5f2ed969d40ac4e759cb9d5c1dfd opened=2026-11-19T01:00:10Z closed=2026-11-19T01:01:12Z before=receipt after=check-verifier

Host witness, row 10 (class `check`, `SIBLING_PR=7009`; statusgen verifyrun appended it):

Verification-Attestation: medici-finance/assay#7101 run=6409b2ad653230897586607f96255619a23dc60f48427079c4fb84bb7f00d4e5 source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Row 9 (check:ci): fail exit=1 in both container brackets, same output digest `72176dd84c60`, which is the sha256 of the single line `LINT: REFUSED configuration; trust-dependent checks could-not-check`. Under v1.0.87 each admitted row runs under a fresh, empty HOME, so the row's `statusgen --lint` finds no roster and refuses its configuration before the verify-outcomes check is reached. The fix, the `--open-bracket --roster-copy` lane (medici-finance/assay#6904, commit `337e8e1b652b`), first ships in v1.0.88. The pinned v1.0.87 host binary and runner image do not carry the flag (`statusgen verifyrun --help` has no `--roster-copy`). Environment, not implementation. Supplemental (no acceptance credit): the same row body, run by hand in the same image with a user-owned roster in HOME, printed `LINT: PASS` with lint exit 0 and no `stream directory verify-outcomes` line.

Row 10 (class `check`): fail exit=4 on the host. That is `gh`'s authentication-required exit. The admitted row environment drops every `GH_*` and `ASSAY_*` variable (statusgen/verifieradmission.go:199-204), so the row starts with no forge credential. Admitted rows have no credential path (medici-finance/assay#4700). Environment, not implementation. Supplemental (no acceptance credit): a scoped verifier-token read at 2026-11-19T01:02:42Z found PR 7009 OPEN and MERGEABLE (opened 2026-11-18T19:27:56Z, adds docs/streams/verify-outcomes/desk-tools/07-20261118T173500Z-21e687b89c69.json). Sibling outcome-record PR 7053 was opened 20:47:05Z and merged 23:08:03Z while 7009 was open.

Fail-first: the risk-bearing selector (`riskBearingRowRe`) matches row 10 only, through "live" in its Expect. `statusgen verifyrun --rows 10 --fail-first --base b7899516cb45d41286eb37aeeed7df887ea2fb33 --delivering-commit c248703b0bab5020a6e592d66150a45cee32212d` refused before any row ran (exit 2) because GIT_CONFIG_COUNT is set in the verifier Git env (medici-finance/assay#6851). No fail-first witness exists, and it is still owed. Row 10 is a forge read whose result does not depend on the tree, so a fail-first run would not discriminate at base either. The selector matching prose in the Expect is a check-definition question for the desk.

RISK-VALUE: DERIVED record digest truncation `[:12]` @ tools/desk/internal/deskkit/verifyoutcomes.go:112 (mirror statusgen/verifyoutcomes.go:166). The brief pins "first 12 hex digits", and 797/797 record names under docs/streams/verify-outcomes/ reproduce their digest.
RISK-VALUE: DERIVED outcomeStreamRe `^[a-z0-9][a-z0-9-]*$` / outcomeNumRe `^[0-9]+$` @ tools/desk/internal/deskkit/verifyoutcomes.go:55-56 (mirror statusgen/verifyoutcomes.go:110-111). These are the brief's patterns verbatim. They allow no slash or dot, so no path traversal.
RISK-VALUE: DERIVED ts layout `20060102T150405Z` @ tools/desk/internal/deskkit/verifyoutcomes.go:165 (mirror statusgen/verifyoutcomes.go:210).
RISK-VALUE: DERIVED blocker-ref shapes `^#([0-9]+)$`, `^([\w.-]+)/([\w.-]+)#([0-9]+)$`, `^https?://[^/]+/([\w.-]+)/([\w.-]+)/(issues|pull|actions/runs)/([0-9]+)(?:[/?#].*)?$` @ tools/desk/internal/deskkit/verifywake.go:748-750. These are exactly the three shapes Task 3(b) names.
RISK-VALUE: NAMED-NOT-DERIVED MaxClockSkew `5 * time.Minute` @ tools/desk/internal/deskkit/verifyoutcomes.go:278 (hand-copied maxClockSkew @ statusgen/verifyoutcomes.go:319). The value comes from the security review, not the brief. Question open as medici-finance/assay#4128.
RISK-VALUE: NAMED-NOT-DERIVED maxBytes `256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:21; side-branch digest `dig[:8]` @ tools/desk/cmd/deskevidence/deskevidence.go:1009 and outcomerecord.go:480. Both are reversible.

Attempts:
- Attempt 1: started=2026-11-19T00:56:15Z finished=2026-11-19T00:57:50Z rows_run=14, disposition=discarded/superseded. Its row results and digests are the same as attempt 2. It had a host roster bind-mounted into the container HOME, which the loader refused as not owned by the row user.
- Attempt 2: started=2026-11-19T01:00:10Z finished=2026-11-19T01:01:12Z rows_run=14, disposition=uncredited/credit-unchecked. This is the witness above. Bracket-digest verdict=match; `--credit` was could-not-check for a witness file outside a work tree.
- Attempt 3: started=2026-11-19T01:04:28Z finished=2026-11-19T01:04:31Z rows_run=1 (row 10, host), disposition=uncredited/credit-unchecked.

**VERIFY: BLOCKED** — rows 1-8 and 11-15 pass (exit 0) under the admitted container bracket. Row 9 is blocked by the environment: no roster in the admitted row HOME under v1.0.87, and the `--roster-copy` fix is unreleased to this pin (medici-finance/assay#6904). Row 10 is also blocked by the environment: admitted rows carry no forge credential (medici-finance/assay#4700), and its fail-first was refused under GIT_CONFIG_COUNT (medici-finance/assay#6851). The hand diagnostics for rows 9 and 10 both point to working code. No implementation defect was found.

### Verification — desk-supervision/24, post-merge, non-implementer (2026-11-24, source f7e97e6a9e47)

Tree-Digest: sha256:4658ba1b5b06e4f45dbbc88207aa95ac62c12d294cd5bccdb02b9cb2937c3324
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7573 run=5fe075c8eebaaa385e711fd0ac01add9631c49edce07cf320a296e3df6b84c4a source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5fe075c8eebaaa385e711fd0ac01add9631c49edce07cf320a296e3df6b84c4a source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 tree=sha256:4658ba1b5b06e4f45dbbc88207aa95ac62c12d294cd5bccdb02b9cb2937c3324 witness=sha256:3a3b5133ce79a4a1f69bd3b21437da7e867b523405623a446f5c30c1c471da0e opened=2026-11-24T17:37:25Z closed=2026-11-24T17:50:36Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#7573 run=5fe075c8eebaaa385e711fd0ac01add9631c49edce07cf320a296e3df6b84c4a source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Verification-Attestation: medici-finance/assay#7573 run=5fe075c8eebaaa385e711fd0ac01add9631c49edce07cf320a296e3df6b84c4a source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Row 9 (check:ci): pass exit=0 in the container bracket above (output digest `f1a401529bb9`). The `--roster-copy` lane (medici-finance/assay#6904) ships in this v1.0.92 pin, so the 2026-11-19 roster refusal no longer occurs.

Row 10 (class `check`): could-not-run exit=127 on the host, in both the plain run and the fail-first run above (output digest `9ba14d0452f2`). The admitted row environment is now an allow-list (`admittedRowPassNames`, statusgen/verifieradmission.go:211-221), and `SIBLING_PR` is not on it. The row's `${SIBLING_PR:?…}` guard therefore aborts the shell, and a non-interactive bash exits 127 on that guard. Every `GH_*` variable and HOME are also dropped, so even with the precondition variable present the row would start with no forge credential (medici-finance/assay#4700). No forge read was made in this run: minting is outside this verifier's scope and personal-account `gh` is not used. The row's own Expect makes this could-not-check with the date, never a pass.

Fail-first: the risk-bearing selector matches row 10 only, through "live" in its Expect. `statusgen verifyrun --rows 10 --fail-first --base b7899516cb45d41286eb37aeeed7df887ea2fb33 --delivering-commit c248703b0bab5020a6e592d66150a45cee32212d` ran this time (the GIT_CONFIG_COUNT refusal of medici-finance/assay#6851 is gone). Its witness above reads `base=b7899516cb45 unproven`, because the row could not run at either end. The row is a tree-independent forge read, so it cannot discriminate base from head even when it can run.

Row 12 (check:ci +dereference): fail exit=1 in the container (output digest `7d87531f2eb7`). A supplemental re-run, with no acceptance credit, of the row's exact command on the host and again in the same image showed the same output in both places. The built binary exits 0 and prints `summary: 11 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing`; the row pins `13 corroborated … 7 unchecked`. The two entries that moved from CORROBORATED to UNCHECKED are this brief's two self-routes, `statusgen/verifyoutcomes_union_test.go` and `.gitattributes` (`follow-up desk-supervision/24`, Task step 8, conditional, medici-finance/assay#1802). The checker now prints for them: "self-route to this brief, but the diff touches none of …" and "self-route: names a component in prose, not a path this root can resolve". The cause is statusgen commit d9083c3a285d ("a self-route corroborates only from the diff", medici-finance/assay#4560), merged in medici-finance/assay#7208 on 2026-11-19 after the 2026-11-19 run's source 62a6169dc364. Row 12 builds the checker from the tree under test, so the stricter rule applies to the immutable c248703b0bab snapshot. The delivered diff and claims are unchanged, and nothing is disproved. The row's Expect pins counts that predate the corrected rule, and its own text says the UNCHECKED entries are only the 7 out-of-scope routes, which is no longer true. This is a check-definition defect: the Expect needs a re-baseline to 11/0/9, with the two self-routes named as UNCHECKED review obligations. It is not an observed failure of the deliverable.

Supplemental host checks (no credit): all 869 record files under docs/streams/verify-outcomes/ reproduce the 12-hex digest in their name (0 mismatches). The legacy docs/streams/verify-outcomes.jsonl and its `merge=union` line in .gitattributes are still present, which is consistent with the conditional retirement step not having run (medici-finance/assay#1802).

RISK-VALUE: DERIVED record digest truncation `[:12]` @ statusgen/evaluation/outcomerecord/outcomerecord.go:86. The brief pins "first 12 hex digits", and 869/869 record names reproduce their digest.
RISK-VALUE: DERIVED outcomeStreamRe `^[a-z0-9][a-z0-9-]*$` / outcomeNumRe `^[0-9]+$` @ statusgen/evaluation/outcome.go:582-583, used by SplitBriefKey (outcome.go:587-599). These are the brief's patterns verbatim. They allow no slash or dot, so no path traversal.
RISK-VALUE: DERIVED ts layout `20060102T150405Z` @ statusgen/evaluation/outcomerecord/outcomerecord.go:115.
RISK-VALUE: DERIVED blocker-ref shapes `^#([0-9]+)$`, `^([\w.-]+)/([\w.-]+)#([0-9]+)$`, `^https?://[^/]+/([\w.-]+)/([\w.-]+)/(issues|pull|actions/runs)/([0-9]+)(?:[/?#].*)?$` @ tools/desk/internal/deskkit/verifywake.go:744-746. These are exactly the three shapes Task 3(b) names.
RISK-VALUE: NAMED-NOT-DERIVED MaxClockSkew `5 * time.Minute` @ statusgen/evaluation/outcomerecord/outcomerecord.go:36, re-exported at tools/desk/internal/deskkit/verifyoutcomes.go:58 (one definition now, no hand copy). The value comes from the security review, not the brief (medici-finance/assay#4128).
RISK-VALUE: NAMED-NOT-DERIVED maxBytes `256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:21; side-branch digest `dig[:8]` @ tools/desk/cmd/deskevidence/deskevidence.go:1067 and outcomerecord.go:484. Both are reversible.

Attempts:
- Attempt 1: started=2026-11-24T17:37:25Z finished=2026-11-24T17:50:36Z rows_run=14 (rows 1-9 and 11-15, container-netns bracket), disposition=uncredited/credit-unchecked. This is the bracketed witness above; bracket-digest verdict=match.
- Attempt 2: started=2026-11-24T17:53:41Z finished=2026-11-24T17:53:57Z rows_run=1 (row 10, host), disposition=uncredited/credit-unchecked.
- Attempt 3: started=2026-11-24T17:54:39Z finished=2026-11-24T17:54:56Z rows_run=1 (row 10 fail-first, host), disposition=uncredited/credit-unchecked.

**VERIFY: BLOCKED** — 13 of the 15 Verify rows pass (exit 0) under the admitted container bracket; every row except 10 and 12 passed. Row 12 is held on its check definition: its pinned summary predates the self-route rule of medici-finance/assay#4560, the delivered claims are unchanged and nothing is disproved, so the row needs a re-baseline, not a code fix. Row 10 is blocked by the environment: an admitted host row receives neither `SIBLING_PR` nor a forge credential (medici-finance/assay#4700), so it could not run. No implementation defect was found.

### Verification — desk-supervision/24, post-merge, non-implementer (2026-12-01, source afc01d2f9a24, brief version 4)

Tree-Digest: sha256:1fc3789db683ef830a08b305c7d0f0d2c8f594b89bc29c40177e387cde2e231e
Container-Image: sha256:5cc2c4576396265dd709999e3d87a8293a6b2192816ba53d5efc15b1d1092228
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7940 run=abde67c5854af1bd4e3e3d96663e00e752f5455c1564d710a9ce2b37b23d6947 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=abde67c5854af1bd4e3e3d96663e00e752f5455c1564d710a9ce2b37b23d6947 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff tree=sha256:1fc3789db683ef830a08b305c7d0f0d2c8f594b89bc29c40177e387cde2e231e witness=sha256:98dd0fba03f4b964fe8c83823759b3caf116c33e398d3ea0c51ae03c7b7cda7d opened=2026-12-01T01:30:04Z closed=2026-12-01T01:32:40Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#7940 run=abde67c5854af1bd4e3e3d96663e00e752f5455c1564d710a9ce2b37b23d6947 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Verification-Attestation: medici-finance/assay#7940 run=abde67c5854af1bd4e3e3d96663e00e752f5455c1564d710a9ce2b37b23d6947 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong

Rows 1-9, 11-15: pass exit=0 in one container-netns admission bracket (runner image v1.0.96@sha256:5cc2c4576396, statusgen v1.0.96, OrbStack Docker engine on a darwin host, `--network none --read-only`). The bracket opened 2026-12-01T01:30:04Z and closed 2026-12-01T01:32:40Z. `statusgen verifyrun --bracket-digest` printed `verdict=match` (witness sha256:98dd0fba03f4).

Credit: `statusgen verifyrun --bracket-digest --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff` printed, for this block's bracket, `credit=not-credited: provenance: L1236 differs from HEAD; an uncommitted line has no author`. On the standalone witness file outside the work tree it printed `credit=could-not-check: --credit needs a --witness file inside a git work tree`. No attempt in this run is credited.

Row 12 (check:ci +dereference): pass exit=0 in the container (output digest `b3cdbd3208b8`). This run is at source afc01d2f9a24, where the brief is at version 4 and row 12 pins `summary: 11 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing` (re-baselined by medici-finance/assay#7786). The row's `grep -Fx` matched that exact line, so row 12 needs nothing further.

Row 10 (class `check`): could-not-run exit=127 on the host, in both the plain run and the fail-first run above (output digest `9ba14d0452f2`). `SIBLING_PR` was exported in the calling shell. The admitted row environment is an allow-list (`admittedRowPassNames`, statusgen/verifieradmission.go:246-257) that carries neither `SIBLING_PR` nor any `GH_*` credential. The row's `${SIBLING_PR:?…}` guard therefore aborts the shell, and a non-interactive bash exits 127 on that guard. Both causes are tracked: the dropped `SIBLING_PR` in medici-finance/assay#7582 (open), and the missing forge credential path for admitted rows in medici-finance/assay#4700 (open). This is an environment hold, not an implementation defect. A supplemental forge read as assay-verifier-app[bot], with no credit, listed the open verifier outcome-record PRs and found every one `MERGEABLE`, which is consistent with the row's expectation.

Fail-first: the risk-bearing selector matches row 10 only, through "live" in its Expect. `statusgen verifyrun --rows 10 --fail-first --base b7899516cb45d41286eb37aeeed7df887ea2fb33 --delivering-commit c248703b0bab5020a6e592d66150a45cee32212d` ran. Its witness above reads `base=b7899516cb45 unproven`, because the row could not run at either revision.

Supplemental host checks (no credit): all 922 record files under docs/streams/verify-outcomes/ reproduce the 12-hex digest in their name (0 mismatches). The legacy docs/streams/verify-outcomes.jsonl and its `merge=union` line (.gitattributes:28) are still present, consistent with the conditional retirement step not having run (medici-finance/assay#1802).

RISK-VALUE: DERIVED record digest truncation `[:12]` @ statusgen/evaluation/outcomerecord/outcomerecord.go:86. The brief pins "first 12 hex digits", and 922/922 record names reproduce their digest.
RISK-VALUE: DERIVED outcomeStreamRe `^[a-z0-9][a-z0-9-]*$` / outcomeNumRe `^[0-9]+$` @ statusgen/evaluation/outcome.go:582-583, used by SplitBriefKey (outcome.go:593-596). These are the brief's patterns verbatim, and they allow no slash or dot.
RISK-VALUE: DERIVED ts layout `20060102T150405Z` @ statusgen/evaluation/outcomerecord/outcomerecord.go:115.
RISK-VALUE: DERIVED blocker-ref shapes `^#([0-9]+)$`, `^([\w.-]+)/([\w.-]+)#([0-9]+)$`, `^https?://[^/]+/([\w.-]+)/([\w.-]+)/(issues|pull|actions/runs)/([0-9]+)(?:[/?#].*)?$` @ tools/desk/internal/deskkit/verifywake.go:744-746. These are the three shapes Task 3(b) names.
RISK-VALUE: NAMED-NOT-DERIVED MaxClockSkew `5 * time.Minute` @ statusgen/evaluation/outcomerecord/outcomerecord.go:36, re-exported at tools/desk/internal/deskkit/verifyoutcomes.go:58 (one definition). The value comes from the security review, not the brief (medici-finance/assay#4128, open).
RISK-VALUE: NAMED-NOT-DERIVED maxBytes `256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:21; side-branch digest `dig[:8]` @ tools/desk/cmd/deskevidence/deskevidence.go:1071 (no longer present in outcomerecord.go at this source). Both are reversible.

Attempts:
- Attempt 1: started=2026-12-01T01:30:51Z finished=2026-12-01T01:32:15Z rows_run=14 (rows 1-9 and 11-15, container-netns bracket), disposition=uncredited/not-credited. This is the bracketed witness above. `--credit` printed `credit=not-credited` for its bracket in this file.
- Attempt 2: started=2026-12-01T01:33:33Z finished=2026-12-01T01:33:38Z rows_run=1 (row 10, host), disposition=uncredited/credit-unchecked. This host table carries no admission bracket, so `--credit` printed no credit line for it and its credit was not checked.
- Attempt 3: started=2026-12-01T01:33:38Z finished=2026-12-01T01:33:50Z rows_run=1 (row 10 fail-first, host), disposition=uncredited/credit-unchecked, for the same reason as attempt 2.

Post-landing credit check: `statusgen verifyrun --bracket-digest --witness docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff` printed `bracket=L1256 header=L1236 witness=sha256:98dd0fba03f4b964fe8c83823759b3caf116c33e398d3ea0c51ae03c7b7cda7d recorded=sha256:98dd0fba03f4b964fe8c83823759b3caf116c33e398d3ea0c51ae03c7b7cda7d verdict=match span-lines=tree-digest:1,container-image:1,attestation:1 credit=credited` for this block's bracket after the Evidence landed; attempt 1 is credited.

**VERIFY: BLOCKED** — 14 of the 15 Verify rows pass (exit 0) under the admitted container bracket, row 12 included against its version-4 Expect. Row 10 is blocked by the environment: an admitted host row receives neither `SIBLING_PR` (medici-finance/assay#7582) nor a forge credential (medici-finance/assay#4700), so it could not run. No implementation defect was found.

Tree-Digest: sha256:dbbd908253167e112b44b9528e9d5f341c216f1dd6be3ec701c4907493c30ad6
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9434 run=da9f9794aebd3de5832347046bfc171bc4020394b8508f9aab1c0c9d0ad1860b source=3202fd14e9a61a55f975357a3779c8d2bbc25c74 brief=docs/streams/desk-supervision/brief-24-per-file-verify-outcomes.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=da9f9794aebd3de5832347046bfc171bc4020394b8508f9aab1c0c9d0ad1860b source=3202fd14e9a61a55f975357a3779c8d2bbc25c74 tree=sha256:dbbd908253167e112b44b9528e9d5f341c216f1dd6be3ec701c4907493c30ad6 witness=sha256:7b1dcabdad773834fd292d9bb78a4728a69ae3ad5d30cdab25cee656251b7b32 opened=2026-12-20T00:15:31Z closed=2026-12-20T00:31:52Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Rows 1-15 ran in one container-netns admission bracket at source 3202fd14e9a6 (attestation medici-finance/assay#9434, claude-opus-5-5, tier strong). Image: pinned verify-runner sha256:41fdda8a038c, carrying statusgen v1.0.104. Engine: Docker on a darwin host, with `--pull never --network none --read-only`, a read-only module cache, a read-only git-history copy and a read-only roster copy. The bracket opened at 2026-12-20T00:15:31Z and closed at 2026-12-20T00:31:52Z. `statusgen verifyrun --bracket-digest` printed `verdict=match span-lines=tree-digest:1,container-image:1,attestation:1` (witness sha256:7b1dcabdad77).

The witness grades 14 rows pass and row 10 could-not-run. No row failed. The passing rows are 1-9 and 11-15. Row 12 matched its version-4 pinned summary, `summary: 11 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing`.

Row 10 (class `check`, the only row the risk-bearing selector matches, through "live" in its Expect): could-not-run exit=127 in the container. The row reads the live forge, and the network-off lane has no forge route. The image has no `gh` binary, and `SIBLING_PR` is unset. The admitted row environment does not carry `SIBLING_PR` (medici-finance/assay#7582), and admitted rows have no forge credential path (medici-finance/assay#4700). The dispatch named no host lane for this row. Its fail-first run at the base commit stays owed: the row cannot execute at either revision in this lane, so it has no base witness. All four brief-wide risk answers are no, so no other row owes a fail-first run.

No row is a cannot-fail form. Rows 9 and 11 end on `test`/`grep` conjunctions and a negated grep, and each can exit non-zero.

Supplemental host checks (no credit): all 1071 record files under docs/streams/verify-outcomes/ reproduce the 12-hex digest in their name, with 0 mismatches. The legacy docs/streams/verify-outcomes.jsonl and its `merge=union` line (.gitattributes:28) are still present. This matches the conditional retirement step not having run yet (medici-finance/assay#1802).

RISK-VALUE: DERIVED — record digest length = `[:12]` @ statusgen/evaluation/outcomerecord/outcomerecord.go:86 — the record layout pins "the first 12 hex digits of the SHA-256 of the file's exact bytes", and 1071/1071 landed record names reproduce it. Landed names are immutable, so this ranks first.
RISK-VALUE: DERIVED — record ts layout = `"20060102T150405Z"` @ statusgen/evaluation/outcomerecord/outcomerecord.go:115 — this is the layout's `<YYYYMMDDTHHMMSSZ>` compaction of an RFC 3339 `Z` timestamp, so a directory listing sorts in time order.
RISK-VALUE: DERIVED — outcomeStreamRe = `^[a-z0-9][a-z0-9-]*$`, outcomeNumRe = `^[0-9]+$` @ statusgen/evaluation/outcome.go:582-583 — these are the brief's validation patterns verbatim, and they admit no slash or dot, so `../x/01` and `X/1` are refused.
RISK-VALUE: DERIVED — blockerRefBareRe = `^#([0-9]+)$`, blockerRefRepoRe = `^([\w.-]+)/([\w.-]+)#([0-9]+)$`, blockerRefURLRe = `^https?://[^/]+/([\w.-]+)/([\w.-]+)/(issues|pull|actions/runs)/([0-9]+)(?:[/?#].*)?$` @ tools/desk/internal/deskkit/verifywake.go:811-813 — these are exactly the three shapes Task 3(b) names: bare `#N`, `owner/repo#N`, and an issue, pull request or workflow-run URL.
RISK-VALUE: NAMED, NOT DERIVED — MaxClockSkew = `5 * time.Minute` @ statusgen/evaluation/outcomerecord/outcomerecord.go:36 — the brief does not set this value. It comes from a later security review, so the brief gives no basis to derive it. It is reversible.
RISK-VALUE: NAMED, NOT DERIVED — maxBytes = `256 * 1024` @ tools/desk/cmd/deskevidence/deskevidence.go:21 — the brief relies on the general cap, which "a single outcome is nowhere near", and does not derive its size. It is a reversible operational bound.

Attempts:
- Attempt 1: started=2026-12-20T00:25:09Z finished=2026-12-20T00:25:43Z rows_run=1, disposition=discarded/superseded. This container run selected rows 1-9 and 11-15. The verifier stopped it while row 1 was executing, before any row finished and before any witness was written, and re-ran it with row 10 included so that every row has a fresh witness in this bracket.
- Attempt 2: started=2026-12-20T00:25:58Z finished=2026-12-20T00:31:37Z rows_run=15 (all rows, container-netns bracket), disposition=uncredited/not-credited. This is the bracketed witness above. Before landing, `--credit --source 3202fd14e9a61a55f975357a3779c8d2bbc25c74` printed `credit=not-credited: provenance: L1296 differs from HEAD; an uncommitted line has no author` for its bracket.

**VERIFY: BLOCKED** — 14 of the 15 Verify rows pass under the admitted container bracket, and no acceptance obligation failed. Row 10 is held by the environment: the network-off lane has no forge, the admitted row environment drops `SIBLING_PR` (medici-finance/assay#7582), and admitted rows have no forge credential (medici-finance/assay#4700). Its fail-first run is owed for the same reason.

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the
stream README table.
