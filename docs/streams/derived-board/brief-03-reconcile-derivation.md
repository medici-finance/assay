---
brief: assay:assay:derived-board:03
title: "`statusgen reconcile` — derive lifecycle state from PRs, witnesses, approvals and rulings; brief-v2 parser"
why: >-
  This is the engine that makes the board stop lying: every lifecycle cell is computed
  from a witness the tool actually read, and a cell the tool could not read is printed
  as unknown with the reason, never as a quiet todo. It also lands the brief-v2 parser
  (reserved graph keys, fail-closed on an unpinned old binary), so the fleet takes one
  schema flag-day instead of two.
wave: 1
depends: ["derived-board/01", "derived-board/02"]
unblocks: ["derived-board/04", "derived-board/08"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-22 by derived-board scoping session
sources:
  - "docs/streams/derived-board/spec.md §2 (derivation table), §4 (online/offline), §5 (brief-v2)"
  - "docs/brief-rules.md rule 30, §Three-state instrument invariant"
  - "statusgen/brieffile.go, statusgen/main.go (verifyrun, the verified→done auto-flip from App approval at head) — the existing derivation pieces this composes"
  - "docs/dependency-graph-design.md §3.3–3.4 — ref grammar + gates:/feathers: shapes to parse and validate"
  - "freshness-checked 2026-08-22 @ f78ea24 — statusgen is tree-only; no GitHub client exists in statusgen/"
exec-tier: strong
exec-tier-why: composes four independent witness sources with precedence + demotion rules; an error here is a board that lies with more authority than before
domain: complicated
consumers:
  - "statusgen/README.md (verbs): fixed-here"
  - "docs/streams/derived-board/spec.md §8 Q2: fixed-here"
version: 7
id: c4f45c56-1898-4dcc-aaaa-d10ecda4df98
files:
    - statusgen/tree/brief.go
    - statusgen/gate/plan.go
    - statusgen/gate/fold_test.go
    - statusgen/record/readme.go
    - statusgen/cli/board.go
    - statusgen/cli/decide.go
    - statusgen/cli/fold_test.go
    - statusgen/testdata/v2-smoke
    - docs/streams/derived-board/spec.md
checks:
  - id: "1"
    class: ci
    run: (cd statusgen && GOWORK=off go test ./gate -run '^(TestHonestPaths|TestReconcileAndFlip|TestTheLatestDeliveryInAnyOrder|TestPassIsBoundToCheckAndCode|TestReviewMustBeIndependentAndCurrent|TestTheLaterOfTwoReviews|TestUnknownNeverPasses|TestHoldStopsEveryTransition|TestWhoMayReviewTheDelivery)$' -count=1 -v) && (cd statusgen && GOWORK=off go test ./rules -run '^(TestPlantedDefects|TestAllThatIsSaid|TestPublishedSchemas)$' -count=1 -v) && (cd statusgen && GOWORK=off go test ./tree -run '^(TestFieldsOfABrief)$' -count=1 -v) && (cd statusgen && GOWORK=off go test ./forge -run '^(TestLoadReadsEachKindOnce|TestFailedReadsAreMissingNotEmpty|TestAJobReadsWithItsOwnToken)$' -count=1 -v)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestHonestPaths \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestReconcileAndFlip \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestTheLatestDeliveryInAnyOrder \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPassIsBoundToCheckAndCode \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestReviewMustBeIndependentAndCurrent \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestUnknownNeverPasses \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestHoldStopsEveryTransition \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPlantedDefects \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAllThatIsSaid \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPublishedSchemas \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestFieldsOfABrief \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLoadReadsEachKindOnce \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestFailedReadsAreMissingNotEmpty \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAJobReadsWithItsOwnToken \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestTheLaterOfTwoReviews \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReviewMustBeIndependentAndCurrent/by_an_unlisted_account \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReviewMustBeIndependentAndCurrent/by_its_author \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReviewMustBeIndependentAndCurrent/of_an_earlier_commit \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReviewMustBeIndependentAndCurrent/then_changes_requested \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestWhoMayReviewTheDelivery \('}
    text: 'exit 0, and each named test passes: the states and what moves a brief from one to the next (delivery, run, review, hold; nothing on unread sources), the fields of a brief and what lint says of wrong ones, and the reads from the forge, where a failed read is missing and never empty. A brief whose gate is model needs an approving review of its delivery, by the reviewer app or by another person on the list of people, never by an unlisted account and never by whoever wrote the change.'
  - id: "2"
    class: host
    run: d=$(mktemp -d) && trap 'rm -rf "$d"' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) && "$d/statusgen" reconcile --root "$PWD" --offline --json > "$d/o" && python3 -c "import json,sys;d=json.load(open(sys.argv[1]));assert d['lookedAt'] is False and 'the forge was not read' in d['reason'];assert 'applied' not in d and all(m['to']!='todo' for m in d.get('wouldApply',[]));r=[x for h in d.get('held',[]) for x in h['verdict']['reasons'] if x['code']=='forge-unread'];assert r and all(x['result']=='unknown' for x in r);print('ok')" "$d/o"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: ok}
    text: 'Without the forge, nothing that only a pull request could show is told as a fact: each such case reads unknown, and no brief is shown as todo. The command then prints ok.'
  - id: "3"
    class: ci
    run: (cd tools/desk && GOWORK=off go test ./cmd/deskread -run '^(TestReconcileOnARefusedLogin)$' -count=1 -v)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestReconcileOnARefusedLogin \('}
    text: 'Exit 0 and named PASS. The forge answers a login with HTTP 401: `statusgen reconcile --apply` reads it through `deskread`, says HTTP 401, ends with could-not-check and writes nothing to the board'
  - id: "4"
    class: host
    run: |-
      unset $(git rev-parse --local-env-vars)
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) && (cd tools/desk && GOWORK=off go build -o "$d/deskread" ./cmd/deskread) || exit 1
      "$d/statusgen" reconcile --root "$PWD" --repo medici-finance/assay --json > "$d/board" 2> /dev/null
      "$d/statusgen" brief derived-board/02 --root "$PWD" --json > "$d/brief" 2> /dev/null || exit 1
      "$d/deskread" change --change medici-finance/assay#80 > "$d/change" 2> /dev/null
      merge=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["items"][0]["change"]["mergeCommitSha"])' < "$d/change" 2> /dev/null) || exit 6
      git cat-file -e "$merge^{commit}" 2> /dev/null || exit 6
      (git clone -q --shared --no-checkout . "$d/copy" && cd "$d/copy" && git checkout -q --detach HEAD &&
        git rm -rq docs/streams/derived-board/records/02 && git reset -q --soft "$merge" &&
        git -c commit.gpgsign=false -c user.name=check -c user.email=check@example.com commit -qm "the files of today") > /dev/null 2>&1 || exit 1
      "$d/statusgen" reconcile --root "$d/copy" --repo medici-finance/assay --json > "$d/again" 2> /dev/null
      cat > "$d/check.py" <<'PY'
      import json, sys
      d = sys.argv[1]
      def read(name):
          try:
              return json.load(open(d + "/" + name))
          except ValueError:
              sys.exit(6)
      board, change, again = read("board"), read("change"), read("again")
      if not board.get("lookedAt") or not again.get("lookedAt") or change["partial"] or not change["items"]:
          sys.exit(6)
      pr = change["items"][0]["change"]
      assert pr["merged"] and "Brief: derived-board/02" in pr["body"].splitlines(), "the pull request does not deliver the brief"
      events = [json.loads(l) for l in open("docs/streams/derived-board/records/02/import.jsonl")]
      at = [(e["delivery"]["repo"], e["delivery"]["pr"], e["delivery"]["merge"]) for e in events if e["kind"] == "delivery"]
      assert at == [("medici-finance/assay", 80, pr["mergeCommitSha"])], "recorded: %s" % at
      assert not [h for h in board.get("held", []) if h["id"] == "derived-board/02"], "the board doubts it"
      found = [(w["from"], w["to"], w["witness"]) for w in again.get("wouldApply", []) if w["id"] == "derived-board/02"]
      if not found and again.get("reason"):
          sys.exit(6)
      assert found == [("todo", "implemented", "#80 @ " + pr["mergeCommitSha"])], "derived: %s" % found
      status = json.load(open(d + "/brief"))["row"]["status"]
      assert status in ("implemented", "verified", "done"), status
      print(status)
      PY
      python3 "$d/check.py" "$d"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '\A(implemented|verified|done)\n?\z'}
      - {kind: exit, op: unknown, value: "6"}
    waits: "Two things are missing. verifyrun hands a check the login of the forge only in the variables that gh reads, and the deskread that this check builds finds no role there, so it reads nothing and the check can only end with 6. And reconcile reads the 500 merged pull requests that changed last, which pull request 80 leaves sooner or later. Either deskread has to take the login that a check is given, and reconcile has to read a pull request that it is told to, or the check has to hand reconcile an answer that gh read."
    text: 'Prints the state of derived-board/02. The board was read with the forge, and the one delivery on record for that brief is the merge that the forge gives today for pull request 80 of this repository, whose text carries the line `Brief: derived-board/02`. Then reconcile has to find that by itself: in a copy with the files of today on top of that merge, and nothing on record for the brief, it moves the brief from todo to implemented, with the same pull request and merge as witness. The number and the merge commit are compared as they are, so no other pull request fits. It needs a login that may read; without one it ends with 6, which means could-not-check. It ends with 6 too when reconcile finds nothing and says that it did not read every merged pull request. Any other answer than the one named here fails.'
    unmatched:
      - It asks the live forge and needs a read token; without one it could not check.
  - id: "5"
    class: host
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) && cp -R statusgen/testdata/v2-smoke "$d/example" || exit 1
      "$d/statusgen" lint --root "$d/example" 2>&1 | grep -E '\[ref-resolves\]$|^LINT: |^PROBLEM'
      "$d/statusgen" eligibility --root "$d/example" 2> /dev/null || exit 1
      "$d/statusgen" queue --json --root "$d/example" 2> /dev/null | python3 -c 'import json,sys; d=json.load(sys.stdin); print("offered:", d["eligible"], len(d["rows"]))'
      "$d/statusgen" lint --root "$d/example" > /dev/null 2>&1
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: "NOTICE: docs/streams/graph-repos.yaml (rec): could-not-check: 1 reference into rec could not be followed: its name is not published. [ref-resolves]\nLINT: PASS\ndemo/01  could-not-check  held by rec:ingest/06(could-not-check)\noffered: 0 0"}
    text: 'The example in `statusgen/testdata/v2-smoke` has one brief that waits for `rec:ingest/06`, in a repository whose name is not published. The lint passes and says that it could not follow the reference. The brief may not start: it is held by `rec:ingest/06`, as could-not-check, and the queue does not offer it. All of it runs on a copy, so nothing in the repository changes.'
  - id: "6"
    class: ci
    run: (cd statusgen && GOWORK=off go test ./gate -run '^(TestReopenedAfterARevert|TestARedRunPromotesNothing|TestADismissedApprovalEndsIt)$' -count=1 -v)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestReopenedAfterARevert \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestARedRunPromotesNothing \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestADismissedApprovalEndsIt \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReopenedAfterARevert/before_it_was_recorded \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReopenedAfterARevert/after_it_was_recorded \('}
    waits: "The tests are there and pass, but they do not show all that section 2 of the spec asks. It says that demotion is automatic. When a merge that is on record is taken back, statusgen leaves the recorded state as it was, and the test opens the work again by hand. That has to be built, or a person has to change the spec."
    text: 'Exit 0, and each named test passes. A merged pull request is taken back and the work is opened again: the old merge moves the brief no more, whether or not it was on record (where it was, the test first sets the recorded state back by hand, because reconcile does not lower it), the open pull request moves nothing, and the next merge does. A red run promotes nothing, and takes away what a green one before it had shown. A dismissed approval does not make a brief done.'
  - id: "7"
    class: host
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      grep -E '^/tmp/statusgen help +# every command and flag$' statusgen/README.md || exit 1
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      "$d/sg" help > "$d/help" && "$d/sg" reconcile --help > "$d/reconcile" || exit 1
      grep -E '^ +reconcile +[^ ]' "$d/help" && grep -E '^ +--apply +[^ ]' "$d/reconcile"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ +reconcile +\S'}
      - {kind: stdout, op: regex, value: '(?m)^ +--apply +\S'}
  - id: "8"
    class: ci
    run: |-
      cd statusgen && export GOWORK=off && go vet ./... || exit 1
      l=$(go list -deps -f '{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}{{"\n"}}{{end}}' .) || exit 1
      echo "$l" | sed -nE 's/^([^ /]*\.[^ ]*) (net|net\/(http|rpc|smtp|textproto).*|crypto\/tls|golang\.org\/x\/net.*)$/network package used by \1/p' | sort -u
      code() { find . -name '*.go' ! -name '*_test.go' -exec grep -hE "$@" {} +; }
      echo "GraphQL: $(code -i graphql | wc -l | tr -d ' ')"
      echo "other programs that ask a forge: $(find . -name '*.go' ! -name '*_test.go' ! -path './needs/*' -exec grep -hE '"(gh|glab|curl|wget)"|exec\.Command(Context)?\(.*"ssh"' {} + | wc -l | tr -d ' ')"
      find runner cli -name '*.go' ! -name '*_test.go' -exec grep -E '\.(Do|Get|Head|Post|PostForm|RoundTrip)\(' /dev/null {} + | grep -vF 'c.Do(os.Args[1:])' | sed -E 's/:[[:space:]]*/: /; s/^/sent: /' | LC_ALL=C sort
      code 'http\.(NewRequest|Get|Head|Post|DefaultClient|DefaultTransport)|net\.(Dial|Listen|Resolver|Lookup)|tls\.' | sed 's/^[[:space:]]*/request: /' | LC_ALL=C sort
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: "network package used by github.com/medici-finance/assay/statusgen/cli\nnetwork package used by github.com/medici-finance/assay/statusgen/runner\nGraphQL: 0\nother programs that ask a forge: 0\nsent: cli/judged.go: answer, err := client.Do(ask)\nsent: runner/modules.go: res, err := client.Do(req)\nrequest: ask, err := http.NewRequestWithContext(ctx, http.MethodGet, at+\"/projects/\"+url.PathEscape(project)+\"/merge_requests/\"+n, nil)\nrequest: req, err := http.NewRequestWithContext(ctx, \"GET\", \"https://api.github.com/repos/\"+name, nil)"}
    text: 'statusgen itself opens no connection to GitHub to read pull requests or issues; it asks the program `deskread`, which may use GraphQL. Two requests are left, each named here with its file and its address. Before the runner fetches Go modules for a check, it asks without a login whether the repository assay is still public. And in a GitLab job, which is given only the start of a long merge request text, `judged.go` reads the rest of the text of that one merge request with the token of the job. A third request, another address or another package that uses the network fails the check'
  - id: "9"
    class: host
    tags: [flow, risk-bearing]
    run: 'F=$(mktemp) && cd statusgen && { go test . -run ''^TestFoldWiresAllInputs$'' -count=1 -v > "$F" 2>&1 && grep -qF -e ''--- PASS: TestFoldWiresAllInputs'' "$F"; } || { echo fold-test-failed; exit 1; }; go run . reconcile --root . --repo medici-finance/assay --json | python3 -c "import json,sys;d=json.load(sys.stdin);assert d[''lookedAt''] and not d.get(''unread''),''a fold read is unread: %s''%d.get(''unread'');bl=[b for b in d[''briefs''] if b[''cell'']==''blocked'' and b[''witness''].startswith(''linked issue label'')];assert bl,''no brief derives blocked from a linked issue label - the fold inputs are not wired (#1787)'';print(''fold-wired'')"'
    expect:
      - {kind: lines, op: contains, value: fold-wired}
      - {kind: exit, op: ==, value: "0"}
    waits: "The test is there again, in statusgen/cli. But statusgen no longer shows a brief as blocked when the issue that it links to carries `question`, `needs-decision` or `help wanted`, as section 2 of the spec asks; only the labels that name a risk hold it. That has to be built, or a person has to change the spec, and then the command has to read the output as it is now."
    text: 'exit 0, output is `fold-wired` — two halves, both needed. (a) The fixture test `TestFoldWiresAllInputs` drives the PRODUCTION `runReconcile` over a git-backed tree and asserts `done` on both gates (gate:model from the bound reviewer''s App approval at the merged head via `decideModelFlip`; gate:human from an anchored Reviewed-cell `human:` stamp), `blocked` from a linked issue label, and no promotion from a red witness. (b) The live read-only run (needs a read token in env, same lane as rows 3/4) reads every fold input with nothing unread, and at least one brief derives `blocked` from a linked issue''s label — a cell the unwired engine could not reach. The live tree is NOT asserted to derive `done`: the fold takes `verified` only from the flip owner''s rule (`flipLatestPass` — the latest strict bold PASS marker with Date/Runner rows naming the verifier at a sha), and at the 2026-10-09 rework no brief''s recorded Evidence meets it (most predate that format), so the live tree derives zero `verified`/`done`; asserting a live `done` would need the fold to accept weaker Evidence than the flip gate does. Re-authored 2026-10-09 from the earlier live `done` count, which counted witnesses the flip owner refuses; the test log goes to a `mktemp` file, not a fixed temp name (2026-10-10, review S12)'
  - id: "10"
    class: host
    tags: [mutation]
    run: 'T=$(mktemp -d) && (cd tools/desk && go build -o "$T/muhar" ./cmd/muhar) && cd statusgen && "$T/muhar" -spec reconcilefold-mutations.json -j 4 > "$T/out" 2>&1; rc=$?; L=$(tail -1 "$T/out"); echo "$L"; n=$(printf ''%s\n'' "$L" | sed -n ''s/^Totals: \([0-9][0-9]*\) caught, 0 NOT CAUGHT, 0 could-not-mutate\.$/\1/p''); [ $rc -eq 0 ] && [ -n "$n" ] && [ "$n" -ge 41 ]'
    expect:
      - {kind: lines, op: contains, value: 'Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.'}
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "41"}
    waits: The list of planted faults that it runs went with the old statusgen. A new one has to be made for the new code.
    text: 'exit 0, output is `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N ≥ 41 — `0 NOT CAUGHT` plus a floor of at least 41 caught, not an exact count, so corpus growth no longer reds the row (re-authored 2026-11-18 per the driver ruling on #2852). The command checks it itself: muhar exits 0 whenever every mutation is caught, however few there are, so a spec that lost mutations below the floor (`40 caught`) must still fail the row, and a last line of any other shape (a NOT CAUGHT or could-not-mutate count above 0) yields no N and fails it too. A count derived from the spec at run time would always match itself, so the floor is a literal. 41 is the spec''s length at this re-baseline (34 → 36 via #2456, the two mutations that stop the fold passing the brief''s `files:` declaration to the delivering-PR resolver; 36 → 41 via #5477, the five `tracking:` cross-repository mutations); a change that adds a mutation no longer re-baselines this row, and one that removes mutations below 41 re-baselines the floor in the same PR — the mutation harness removes each guard the fold relies on, one at a time, and the fold suites redden for every one: the anchored and relay-stripped human stamp, the held-row and closure-audit refusals, verifier provenance, the version read at the run''s sha, approval could-not-check, the at-head and gate checks in `isDone`, the merged-PR overlay requirement and the ListPRs merged check, PR entries filtered from the issues read, issues paging and the page cap, the failed labels read, the `--apply` refusal on unread inputs, and the witnessed-row write; and (2026-10-10 review round 2) every surviving could-not-check guard one fixture each — the tree read''s undecided map and its copy into the fold input, `Undecided` consulted before the merged-PR gate, the version and provenance read failures, the coverage release, the pass-code clause of the closure audit, the failed tree load, the undecodable issues page, the in-progress half of the passing-witness rule, the apply guard on a witness-sourced row with no merge, and the three `--backfill` guards over a passing-witness todo cell (admitted, open trailer PR excluded, gate:model `done` not decided); and (2026-10-11 review round 3) the read-only `--backfill` preview''s shared whole-run refusal — the preview listing rows `--apply` refuses, and the unread raw pull list dropped from the refusal. The positive control (the witness map left unwired, the #1787 defect) must also be caught, or the harness reports itself broken and the row fails. Added 2026-10-09 (`+mutation`: this change alters `lifecycle.go`, a control this brief declares)'
  - id: Q2
    class: model
    target: 'Does a brief with `blocked-by: env` now show as blocked? Section 2 of the stream spec asks for it, but the fold never reads the key, so such a brief shows as todo or in-progress. A good answer names the code and a fixture, and shows that the spec now states how a partial merge counts.'
---

# Brief 03 — `statusgen reconcile` + brief-v2 parser

## Context
files:
- `statusgen/brieffile.go` — accept `schema: brief-v2`; parse the hierarchical `brief:` (`<cell>:<repo>:<stream>:<NN>`) and validate cell/repo against `graph-repos.yaml` and stream/NN against the path; resolve elided refs; parse `version:` (int ≥ 1) and PROBLEM a Task/Verify diff without a bump (needs the merge-base — same plumbing the existing Status-transition lint uses); witness rows carry `version`, and the lifecycle fold demotes a witness whose version ≠ the brief's to `unknown (witness for vN, brief is vM)`; parse `gates:` / `feathers:` into typed structs; parse `id:` (uuid v4 shape, PROBLEM on duplicate ids across the tree), `supersedes:` (refs, validated), Verify-row `id`/`target`; validate refs against the §3.3 grammar and `docs/streams/graph-repos.yaml` (planned) — created by brief 01; PROBLEM on unknown edge `type`; gating behaviour NOT implemented (reserved).
- `statusgen/lifecycle.go` (new) — the pure derivation: inputs `{briefs, prRecords, witnesses, approvals, rulings, issueLabels, lookedAt}` → per-brief `{cell, reason, witnessRef}`. No I/O. Precedence and demotion per spec §2.
- `statusgen/ghfetch.go` (new) — the ONLY network code: list PRs (open + merged, paged, with bodies and merge SHAs), reviews at head, issue labels. Token from `GITHUB_TOKEN` / `--token-file`; read-only endpoints only; every failure returns `lookedAt=false` with the HTTP status, never an empty "nothing found".
- `statusgen/main.go` — new verb `reconcile [--root . --repo owner/name --json --offline]`; `--lint` gains the offline arm (PR-derived cells `unknown (offline)`).
- `statusgen/lifecycle_test.go` — the fixture matrix: one per row of the spec §2 table plus demotion cases (reopened PR, red witness, dismissed approval) and the offline arm. (Authored above as `statusgen/testdata/lifecycle/`; the matrix landed inline in the test file — text corrected 2026-10-09, the /03 half of #1909.)

facts:
- Cell precedence (highest witnessed wins): `done` > `verified` > `implemented` >
  `in-progress` > `blocked` > `todo`; `unknown` replaces any PR-derived cell when
  `lookedAt=false`. `blocked` overlays `in-progress`/`todo` only.
- `in-progress` = ANY open PR with the trailer (draft included) — spec Q2 settled here.
- Multiple merged PRs with the same trailer: the brief is `implemented` at the LATEST merge
  SHA; the others are listed in the witness. Shards of a `parallel-streams:` brief name the
  parent and are one PR anyway.
- `verified`/`done` derivation is the EXISTING code path (`verifyrun --check`, approval at
  head); this brief calls it, it does not reimplement it.
- Repeatability: `reconcile --json` output is deterministic given the same inputs; the
  fixtures assert byte-equal JSON.
- Rate limits: one list call per repo per run, paged; never per-brief calls.

## Ground rules
- NEVER git push / trigger workflows. Commit on the feature branch only.
- Stop at `implemented`.
- Every negative the tool prints must be paired with evidence it looked (the search ran,
  the page count, the timestamp). A row rendering `todo` with `lookedAt=false` is a bug,
  not a default.

## Task
1. brief-v2 parse + validation in `brieffile.go`; fixtures for each reserved key and for
   a v2 brief under an old `schema:` expectation (PROBLEM names the file and says
   "tree is brief-v2; this statusgen predates it" when the binary is pre-v1 — wording
   lives here even though the refusal ships in v1.0.0).
2. `lifecycle.go` + the full fixture matrix.
3. `ghfetch.go` against the REST API (no GraphQL dependency), with a recorded-response
   test double; no live network in `go test`.
4. `reconcile` verb + `--lint` offline arm + `statusgen/README.md` verb entry.

## Verify (executable — no prose-only DoD items)

## Evidence
### Non-implementer verifier run — VERIFY: FAIL (row 4 — stale Verify-row anchor, not an engine defect); rows 3/4 re-run ONLINE read-only per the desk online-read-only-lane ruling — 2026-09-06 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `5d20ff9`
Runner ≠ implementer. Isolated worktree off origin/main. statusgen built from this worktree's source, not PATH. Envelope: KUBECONFIG=/dev/null; rows 3+4 online read-only (verifier read token) — the sanctioned online lane for read-only forge reads; no mutating/cluster call. `gate: model`, all risk `no`. This supersedes the prior offline "BLOCKED (rows 3/4 could-not-check)" run — rows 3/4 are now RUN.


`RISK-VALUE: DERIVED — maxPages = 20 @ statusgen/ghfetch.go:104 (with perPage = 100 @ :103) — a hard cap against a malformed Link-header page loop; 20×100 = 2000 PRs bounds medici-finance/assay (~#468 highest, >4x headroom) so no witness is silently truncated; wrong value truncates but is reversible by edit+redeploy. Fail-closed guard: status != http.StatusOK → lookedAt=false @ ghfetch.go:111 (paired :156) — the literal is the 200 protocol constant, not a tunable; proven by row 3's clean 401→lookedAt=false. version:=1 legacy default @ reconcile.go:133 reversible, ranks last.`
**VERIFY: FAIL — row 4 (stale Verify-row anchor), NOT an engine defect.** The reconcile engine is sound: 75 PR-witnessed cells derive correctly online (incl. this brief's own → PR #199), rows 1-3,5-8 PASS, the fail-closed 401 path works (row 3). Row 4 asserts a specific anchor (desk-containers/02 + PR #67 trailer) that live data no longer satisfies — PR #67 merged without a `Brief:` trailer (its board-flip was PR #74), so the engine correctly returns todo and the row's assertion fails. Per the verifier contract an unmet written expectation is not a pass → stays `implemented`; re-anchor row 4 to a trailer-carrying deliverable (or re-record PR #67's trailer). Counts in CFR (checked-fail on the artifact per the desk ledger ruling). Re-baseline routed.

<!-- appended at implementation time -->

Implemented on `feat/derived-board-03`. New files: `statusgen/lifecycle.go` (pure
derivation), `statusgen/ghfetch.go` (the only network code — REST, no GraphQL),
`statusgen/briefv2.go` (brief-v2 parser/validator), `statusgen/reconcile.go` (the
verb); `brieffile.go` recognizes `schema: brief-v2` and parses its reserved keys;
`main.go` dispatches the `reconcile` verb. Fixture root `statusgen/testdata/v2-smoke/`.


Fail-first (clause 9) — each new guard shown reddening on mutated code, then restored:
- three-state offline invariant: `!LookedAt` cell `"unknown"`→`"todo"` reddens
  `TestLifecycleCellUnknown` (`want unknown, got "todo"`) and `TestLifecycleOffline`.
- ghfetch three-state: a non-200 returning `lookedAt=true, ""` (fail-open) reddens
  `TestGHFetchAuthFailure` (`an auth failure must be lookedAt=false`).
- brief-v2 edge typing: disabling the edge-type check reddens
  `TestBriefV2GatesEdgeValidation` (`bad edge type should be a PROBLEM; got []`).

### Non-implementer verifier run — VERIFY: PASS on offline rows; BLOCKED (offline→online hand-off) — 2026-09-01 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `63a7a8a`

Runner ≠ implementer. Own temp worktree off `origin/main`, offline (`KUBECONFIG=/dev/null`); rows run from inside `statusgen/`. **Held at `implemented`** — the two live-forge rows (3, 4) are could-not-check under the offline envelope and are the online-lane hand-off; the offline half is fully checked-clean.


`RISK-VALUE: DERIVED` — the fail-closed three-state guard `if status != http.StatusOK { return nil, false, httpReason(status, body) }` @ `statusgen/ghfetch.go:111` (paired at `:157`): any non-200 yields `lookedAt=false` + the HTTP status, never an empty "nothing found" — derived from the brief's three-state invariant, proven by `TestGHFetchAuthFailure` (the machinery behind row 3). Secondary hard-bound literal `const maxPages = 20` @ `statusgen/ghfetch.go:104` (page-loop cap).

**VERIFY: BLOCKED (offline→online hand-off)** — all six offline rows (1,2,5,6,7,8) checked-clean by a non-implementer; rows 3 and 4 are live-forge could-not-check and stay for the online/live-forge verify lane (exact commands recorded above). **Status held at `implemented`** — a could-not-check is not a pass; the online lane owns rows 3/4 and the completion flip.
### Non-implementer verifier run — VERIFY: FAIL (row 4 — reconcile engine defect, PR-witness matching broken by the brief-v2 id flag-day) — 2026-09-15 sonnet-5-verifier (verify-desk dispatch), merged main `0bf1166`

Runner ≠ implementer. Isolated worktree off `origin/main` (HEAD == `origin/main` == `0bf1166`).
statusgen built from this worktree's source, not PATH. Envelope: `KUBECONFIG=/dev/null`; rows
3+4 run ONLINE read-only (verifier read token) — the sanctioned online lane for read-only
forge reads used by the two prior verifier runs on this brief; no mutating/cluster call.
`gate: model`, all risk `no`.


`RISK-VALUE: DERIVED — maxPages = 20 @ statusgen/ghfetch.go:106 (paired perPage = 100 @ :105)` —
hard cap against a malformed Link-header page loop; 20×100 = 2000 PRs bounds
`medici-finance/assay`'s real PR count with headroom (largest observed PR # in this run: 199),
so no witness is silently truncated; wrong value truncates but is reversible by edit+redeploy.
`RISK-VALUE: DERIVED — fail-closed guard `status != http.StatusOK` @ statusgen/ghfetch.go:113`
(paired `:173`) — the literal is the HTTP 200 protocol constant, not a tunable; re-proven live
by row 3 of this run (`GITHUB_TOKEN=invalid` → clean `lookedAt=false`, `HTTP 401: Bad
credentials`). `version = 1` legacy default @ `statusgen/reconcile.go:207` is reversible and
ranks last — unrelated to the row-4 defect, which is a match-logic bug, not a wrong literal.

**VERIFY: FAIL — row 4, a live engine defect, not a stale test anchor.** Rows 1,2,3,5,6,7,8
PASS clean. Row 4 fails because `reconcile`'s PR→brief witness matching does not resolve
legacy flat-form `Brief:` trailers (every merged PR in this repo's history, written before
the `derived-board/07` flag-day migration) against the post-migration hierarchical brief
`id`s — an exact-string match that can now never succeed, so **100% of PR-derived cells
(176/176) read `todo`**, masking every real completion the tree has, including this brief's
own deliverable (PR #199). This is worse than a cosmetic regression: it is precisely the
"board that lies with more authority than before" failure this brief's own `exec-tier-why`
flags as the highest-severity outcome for a derivation-engine bug. Status stays `implemented`
— no flip. Bug filed on `medici-finance/assay` (the repo the defect lives in) per the
verify-desk escalation contract; see the filed issue for the reproduction and root-cause
detail above.
### Non-implementer verifier re-run — VERIFY: FAIL (stale Verify-row anchors, not engine defects) — sonnet-5-verifier (verify-desk dispatch), @ merged main `951ca784d100a7d201a28a34033da6709ec2ec8f`, 2026-09-18

Runner ≠ implementer. Own detached temp worktree off origin/main. Offline envelope observed (`KUBECONFIG=/dev/null`). No PR opened, no push, no status flip attempted.


Full-package sanity: `go test ./...` ok (30.4s), `go build ./...` clean. Scope traceability: all 8 rows map 1:1 to their Verify rows; no invented scope.

RISK-VALUE: DERIVED — fail-closed guard `status != http.StatusOK` @ statusgen/ghfetch.go:113,173 — re-proven live via row 3 (invalid token → clean lookedAt=false). Top-ranked per the brief's own exec-tier-why ("a board that lies with more authority than before").
RISK-VALUE: DERIVED — `maxPages=20`/`perPage=100` @ statusgen/ghfetch.go:105-106 — bounds 2000 PRs; headroom vs real max PR# has shrunk from >4x (2026-09-06) to ~1.54x now (PR #1301) — still safe, flagged as a watch-item for the coordinator.
RISK-VALUE: NAMED, NOT DERIVED — `version := 1` legacy default @ statusgen/reconcile.go:203/207 — reversible operational default, unrelated to either failing row.

VERIFY: FAIL — rows 1,2,3,6,7,8 checked-clean. Rows 4 and 5 fail as literally written but both are stale Verify-row anchors from later, unrelated, in-scope changes (id-format flag-day; gates: becoming gating), not regressions in this brief's own code — third consecutive verify cycle (2026-09-06, 2026-09-15, 2026-09-18) hitting a different staleness cause on the same table. Filed medici-finance/assay#1305 recommending a re-baseline of rows 4 and 5. Status stays implemented, not advanced.

### Worker re-baseline of Verify rows 4+5 — 2026-09-19 glm-5.3[1m] worker (worker-desk dispatch), main `e41092057`

Verify-table maintenance per the verifier-filed issue #1305 (third staleness cycle on this
table; no engine change). Rows 4 and 5 re-anchored — row 4's lookup made id-shape-tolerant,
row 5's expected substring moved to the post-#1251 eligibility wording — and `version:`
bumped 1→2 (Verify-table edit after first dispatch). Fail-first reds observed on this tree
before the edit; greens observed with the re-baselined rows after:

| row | red — row as written, pre-edit | green — re-baselined row |
|-----|--------------------------------|--------------------------|
| 4 | flat literal `x['id']=='derived-board/02'` matches 0 of the briefs in live `reconcile --json` output (`lookedAt=true`, online read-only worker token; run per the verify lane the verifier passes use) → the row's `[0]` IndexErrors | `x['id'].endswith(':derived-board:02')` → `assay:assay:derived-board:02`, cell `implemented`, witness `PR #80 (merged c93ae91)`; assertion passes, prints `implemented` |
| 5 | `rc=0` but `gates: 1 edge (reserved, not gating)` absent (0 occurrences); observed `[eligibility-could-not-check] demo/01: held by rec:ingest/06 — could-not-check (alias rec is unpublished…)` | same command, new substring present, `LINT: PASS` |

Full-tree `--lint` before and after the edit: `LINT: PASS` both times, no new PROBLEM; one new
advisory NOTICE appears with the branch diff and is expected — `[verify-obligation]` derives a
`+flow` row as owed because the brief's authored `files:` continuation prose names
`docs/streams/graph-repos.yaml` (top-level `docs`) beside the `statusgen/` paths, so the
declared-path span is 2. This branch changes no component boundary (Verify-table maintenance
on this brief plus its changelog fragment), so the flow row genuinely does not apply; the
disposition is the notice's own review-time branch — said why in review on the PR, no `Class`
cell added (reshaping this table has already caused three staleness cycles). The generated Briefs table needs no edit:
the row's Status cell was `implemented` before and after (PR-witnessed; the maintenance PR
carries the same `Brief:` trailer and does not advance lifecycle), and the table is
single-writer generated.

### Non-implementer verifier run — VERIFY: BLOCKED — 6/8 pass, 2 could-not-check, 0 fail (offline→online hand-off; rows 3 and 4 need live forge state) — 2026-09-23 claude-opus-4-8-verifier

Runner is not the implementer. Isolated detached worktree cut off origin/main at the merged head (HEAD == origin/main == 39866201ce48acdce1f9b14d1cae38eb2b7eff38). statusgen tests/binary built from this worktree's own source. Offline envelope observed: KUBECONFIG=/dev/null; I ran no network command myself. Rows 1, 2, 5, 6, 7, 8 are checked-clean by direct offline execution. Rows 3 and 4 require live GitHub state, so under the offline dispatch envelope they are could-not-check by this verifier; the desk-mandated verifyrun witness (which had network on this host) executed both live and they passed exit 0 — recorded below as corroboration only, not as this verifier's sign-off. gate: model, all risk no.


RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:105 paired with maxPages = 20 @ statusgen/ghfetch.go:106 — a hard page-loop cap so a malformed Link header cannot spin forever; 20 x 100 = 2000 PRs bounds this repo's real PR count. Headroom has shrunk over prior passes (largest observed PR number in the 2026-09-18 run was #1301, ~1.5x headroom, versus >4x in 2026-09-06). Still safe today, but a shrinking margin: if the repo's PR count approaches 2000, witnesses would be silently truncated. Wrong value is reversible by edit + redeploy. Flagged as a coordinator watch-item.

RISK-VALUE: DERIVED — fail-closed guard: status != http.StatusOK returns nil, false, httpReason(status, body) @ statusgen/ghfetch.go:113-114 — the literal is the HTTP 200 protocol constant, not a tunable; it is the three-state invariant the brief pins as hard (a non-200 must yield lookedAt=false with the status, never an empty "nothing found"). Corroborated live by row 3's clean 401 fail-close via the verifyrun witness.

RISK-VALUE: NAMED, NOT DERIVED — version legacy default = 1 @ statusgen/reconcile.go:203 and reconcile.go:207 — a reversible operational default applied when a brief carries no version; ranks last by irreversibility, unrelated to any failing/held row. No derivation attempted (out of scope for an offline pass; reversible knob).

Rows 3-4 need live forge state (online-lane hand-off). The verifyrun witness's row-1 fail is an instrument artifact: it scores only the last statement of a three-statement row; direct run is 17/14/5, all green.

### Non-implementer verifier run — VERIFY: PASS (8/8 rows as written; rows 3-4 run online read-only) — 2026-09-27 claude-opus-5-5-verifier (verify-desk dispatch), merged main `9585b4b6cc2e`

Runner is not the implementer. Isolated detached worktree cut off origin/main (HEAD == origin/main == 9585b4b6cc2ea8d35d367fb912e7c8216a765ba3). statusgen built from this worktree's own source via go run, not PATH. KUBECONFIG=/dev/null; no cluster or production endpoint touched. Rows 3 and 4 were run as read-only GitHub REST reads (row 3 with a deliberately invalid token; row 4 with the verifier App's read token) — the read-only forge lane the 2026-09-06, 2026-09-15 and 2026-09-18 passes used. gate: model, all risk no. Execution witness below.


Per-row key output (direct execution by this verifier, rows run from inside statusgen/ except row 7 at the repo root, under bash):

- Row 1: exit 0 per suite — Lifecycle=17, BriefV2=14, GHFetch=5, sum 36 (≥ 14); zero FAIL and zero SKIP lines across the three suites. PASS. The witness row above scores `fail` because verifyrun reads only the LAST count the three-statement row prints (GHFetch=5) against the ≥ 14 minimum; the Expect cell's own parenthetical (7 cells + 3 demotions + offline + 3 v2-parse cases) is a sum across the three suites, which holds. This is a check-definition shape, not an engine defect: the row as authored can never produce a passing witness, so `verifyrun --check` on this brief reports 7 pass, 1 fail indefinitely. Re-baseline suggestion: one summed count, e.g. a single `go test . -run 'Lifecycle|BriefV2|GHFetch' -count=1 -v | grep -c '^--- PASS'`.
- Row 2: exit 0, `ok` — 287 briefs read, all 287 pr-source cells render unknown under the offline arm.
- Row 3: exit 0, `ok` — lookedAt=false, reason "HTTP 401: Bad credentials" (read-only REST call with a deliberately invalid token; fail-closed).
- Row 4: exit 0, prints `implemented` — derived-board/02 (id assay:assay:derived-board:02) cell implemented, witness "PR #80 (merged c93ae91)"; whole run lookedAt=true, 287 briefs: 177 implemented, 11 in-progress, 99 todo. This brief's own cell: implemented, witness PR #1358.
- Row 5: exit 0, LINT: PASS, rc=0; output contains `[eligibility-could-not-check] demo/01: held by rec:ingest/06 — could-not-check (alias rec is unpublished ...)`. The fixture file the row writes was moved out of the worktree afterwards.
- Row 6: exit 0 — 13 (≥ 3).
- Row 7: exit 0 — 5 (≥ 1).
- Row 8: exit 0 — go vet clean; no graphql match in ghfetch.go, reconcile.go, lifecycle.go, briefv2.go.

What changed since the prior receipts (2026-09-07 verify-fail 7/8 on the stale row-4 anchor; 2026-09-24 blocked 6/8 with rows 3 and 4 could-not-check under the offline envelope): the Verify table and the brief body are unchanged; lifecycle.go, reconcile.go and briefv2.go are byte-identical to the 2026-09-24 receipt's hashes; ghfetch.go gained two additive read-only getters (issue comment, issue) for the corroborate ruling-link check (#1571), and brieffile.go, main.go and statusgen/README.md gained budget/outcome and corroborate additions (#1549, #1571, #1593) that do not touch the reconcile path. The substantive change in this pass is that rows 3 and 4 were RUN as read-only forge reads instead of being held as could-not-check, so the prior environment blocker is cleared.

Risk-bearing value enumeration (step 1) over the files this brief introduced or changed (ghfetch.go, reconcile.go, lifecycle.go, briefv2.go, and the brief-v2 branch of brieffile.go):

- perPage = 100 @ statusgen/ghfetch.go:107
- maxPages = 20 @ statusgen/ghfetch.go:108
- status != http.StatusOK (200) fail-closed guard @ statusgen/ghfetch.go:115 and :175
- reviews page size per_page=100 (single page, no paging) @ statusgen/ghfetch.go:170
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:54
- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:47
- uuidV4Re (version nibble 4, variant [89ab]) @ statusgen/briefv2.go:78
- version must be >= 1 @ statusgen/briefv2.go:420; legacy default version = 1 @ statusgen/briefv2.go:205 and statusgen/reconcile.go:203, :207
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:108
- reconcileOK = 0, reconcileUsageErr = 2 @ statusgen/reconcile.go:47-48

Ranked by irreversibility: nothing here is irreversible — every value is corrected by an edit and a redeploy, and the tool only reads. Highest consequence is the page cap, because exceeding it silently truncates the witness set; next the fail-closed guard (the three-state invariant); the rest are reversible knobs or format validators.

RISK-VALUE: DERIVED — maxPages = 20 @ statusgen/ghfetch.go:108 (with perPage = 100 @ :107) — bounds the list at 2000 PRs against a malformed Link-header loop. This repository holds 1125 PRs today (search total_count; highest issue/PR number 1738), so the cap has about 1.78x headroom and no witness is truncated now. Watch-item, stated as a fact: when page 20 comes back full the loop exits with lookedAt=true and no truncation signal (ghfetch.go:109-126), and because the list is newest-first the dropped PRs are the OLDEST merges — the ones witnessing long-finished briefs — which would then derive todo with "PR search ran". Past 2000 PRs that is a negative printed without having looked; the fix is a lookedAt=false or explicit truncation reason on a full final page, not a larger constant.

RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:115 (paired :175) — the literal is the HTTP 200 protocol constant, not a tunable; it carries the brief's hard three-state invariant (any non-200 yields lookedAt=false with the status, never an empty "nothing found"). Re-proven live by row 3 in this pass (401 leads to lookedAt=false).

RISK-VALUE: NAMED, NOT DERIVED — legacy version default = 1 @ statusgen/reconcile.go:203/207 (and briefv2.go:205) — a reversible default for briefs that carry no version; ranks last. Open question for the desk only in the sense that no derivation was attempted; it is unrelated to any row.

Observation (not a Verify row; material, for the desk to route): the `reconcile` verb never populates the verified/done/blocked inputs of the lifecycle fold. LifecycleInput carries Witnesses, Approvals, Rulings and IssueLabels (statusgen/lifecycle.go:83-92), and deriveOne overlays verified/done and blocked from them, but the only production callers — the reconcile verb (statusgen/reconcile.go:88-112) and the regen drift comparator (statusgen/regen.go:91-110) — set only Briefs, PRs, LookedAt and Reason; a repo-wide search finds no non-test assignment to the other four. The live cell therefore tops out at `implemented`: in this pass's online run no brief derived verified or done, while about 84 briefs whose README row reads done derived implemented and 3 README-blocked briefs derived todo. That contradicts this brief's own facts line ("verified/done derivation is the EXISTING code path (verifyrun --check, approval at head); this brief calls it") and its title ("from PRs, witnesses, approvals and rulings"). No Verify row catches it — row 4 accepts implemented as well as verified or done, and the fixture tests feed the maps directly. ghfetch.ReviewsAtHead exists but has no caller outside its test. The regen drift comparator will report every done brief as drift. The row verdict stands at PASS; this gap needs its own filed item (verified/done/blocked overlay unwired in the reconcile verb) and possibly a Verify row that asserts a known-done brief derives done.

VERIFY: PASS — 8/8 Verify rows pass as written on merged main 9585b4b6cc2e by direct execution (rows 3 and 4 as read-only forge reads). The execution witness scores row 1 fail because of the three-count row shape above (7 pass, 1 fail on `verifyrun --check`), so the witness gate will not clear this brief until row 1 is re-baselined. gate: model, all risk no.
### Non-implementer verifier run — VERIFY: PASS (8/8 rows as written; rows 3-4 run online read-only) — 2026-10-01 claude-opus-5-5[1m] verifier (verify-desk dispatch), merged main `024c87b01aba`

What moved since the last run (2026-09-27 PASS at 9585b4b6cc2e, whose Evidence PR was closed because its Runner cells did not carry the verifier App stamp form): the brief's Verify table and body are unchanged (the only diff to the brief is the 2026-09-27 Evidence block). statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go and statusgen/briefv2.go have no diff against 9585b4b6cc2e. statusgen/brieffile.go gained only critical-tier ride-along fields (Unblocks, IssueRefs) and comment text (#1822, #1948). statusgen/README.md gained 22 lines (#1808, #1822). None of these touches the reconcile path. This pass re-runs every row and stamps each Runner cell with the verifier App identity.

Runner is not the implementer. Isolated detached worktree cut off refs/remotes/origin/main (HEAD == origin/main == 024c87b01aba8f6c7dd7ccd939e647a9b936be09). statusgen was built from this worktree's own source via go run, not from PATH. KUBECONFIG=/dev/null. No cluster or production endpoint was touched. Row commands ran under bash from inside statusgen/, except row 7, which ran from the repo root. Row 3 made a read-only GitHub REST read with a deliberately invalid token. Row 4 made a read-only REST read with the verifier App's read token. No forge write was made. gate: model; risk metadata is present and every field reads no.


Scope traceability: every Evidence row above discharges the Verify row of the same number. No verified work maps to no Verify row.

Row 1 shape note (already filed as #1909, still open): the row prints three counts and only the sum meets the Expect. A tool that reads just the last count (GHFetch=5) will score the row below its ≥ 14 minimum, even though the Expect's own parenthetical is a sum across all three suites and that sum holds. As a cross-check, this pass also ran the summed single-count form `go test . -run 'Lifecycle|BriefV2|GHFetch' -count=1 -v | grep -c '^--- PASS'`, which printed 36 with exit 0. This pass did not run statusgen verifyrun, so no witness table is attached. The desk's landing step produces the witness.

Risk-bearing value enumeration (step 1) covered the files this brief introduced or changed: statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go, and the brief-v2 branch of statusgen/brieffile.go. The brieffile.go delta since the last run adds no literal.

- perPage = 100 @ statusgen/ghfetch.go:107
- maxPages = 20 @ statusgen/ghfetch.go:108
- status != http.StatusOK (200) fail-closed guard @ statusgen/ghfetch.go:115, paired at :175
- reviews per_page=100 (single page) @ statusgen/ghfetch.go:170
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:54
- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:47
- uuidV4Re (version nibble 4, variant 8/9/a/b) @ statusgen/briefv2.go:78
- version lower bound: Version < 1 is refused @ statusgen/briefv2.go:420; legacy default version = 1 @ statusgen/briefv2.go:205 and statusgen/reconcile.go:203, :207
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:108
- reconcileOK = 0, reconcileUsageErr = 2 @ statusgen/reconcile.go:47-48

Ranked by irreversibility: none of these is irreversible. The tool only reads, and an edit plus a redeploy corrects any of them. The page cap ranks first because exceeding it truncates the witness set silently. The fail-closed status guard ranks second because it carries the three-state invariant. The rest are reversible knobs or format validators.

RISK-VALUE: DERIVED — maxPages = 20 @ statusgen/ghfetch.go:108 (with perPage = 100 @ :107) — the cap bounds the list at 2000 PRs so a malformed Link-header loop cannot spin forever. This repository holds 1246 PRs today (read-only search total_count; the highest issue/PR number is 1967), so the cap has about 1.6x headroom and no witness is truncated now. Headroom has fallen from about 1.78x at the last run. Watch-item: if page 20 comes back full, the loop exits with lookedAt=true and no truncation signal. The list is newest-first, so the dropped PRs would be the oldest merges, and those briefs would then derive todo as though the search had looked. The fix is to report lookedAt=false or an explicit truncation reason on a full final page, not to raise the constant. Filed as #1969 during this run.

RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:115 (paired :175) — the literal is the HTTP 200 protocol constant, not a tunable. It enforces the brief's hard three-state invariant: any non-200 response yields lookedAt=false with the status, never an empty "nothing found". Row 3 re-proved this live in this pass (401 → lookedAt=false).

RISK-VALUE: NAMED, NOT DERIVED — legacy version default = 1 @ statusgen/reconcile.go:203/207 (and statusgen/briefv2.go:205) — a reversible default for briefs that carry no version. Deciding whether it should be stated and pinned or reported as could-not-check is a design choice, not a derivation this verifier can make. That question is already routed as #1910 (open).

Observation, not a Verify row: the reconcile verb still never populates the lifecycle fold's verified/done/blocked inputs. The live run above derived no brief as verified or done, so live cells stop at implemented. This is already filed as #1787 (open). No Verify row catches it, because row 4 also accepts implemented.

rows_passed=8 rows_total=8

RISK-VALUE: DERIVED — maxPages = 20 @ statusgen/ghfetch.go:108 — 2000-PR bound vs 1246 PRs today (about 1.6x headroom); truncation on a full final page is unsignalled (filed #1969). RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:115 — protocol constant enforcing fail-closed lookedAt=false. RISK-VALUE: NAMED, NOT DERIVED — version default = 1 @ statusgen/reconcile.go:207 — routed as #1910.

VERIFY: PASS

### Non-implementer verifier re-run: 2026-10-02T22:19:03Z (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main e1d99484ffd91b649ea45e10a1cecf4ba2a4924b

Runner is not the implementer. Isolated detached worktree at merged main e1d99484ffd91b649ea45e10a1cecf4ba2a4924b; the worktree was not moved. statusgen was built from this worktree's own source via go run for the rows. KUBECONFIG=/dev/null; no cluster or production endpoint was touched. Row commands ran under bash exactly as authored, from the repo root. Disclosures: every row ran with a throwaway HOME and with TMPDIR pointed at the verifier's own scratch directory (Go build and module caches left at their normal locations), so nothing was written to the system temp directory or the live audit log. Row 3 made a read-only REST read with a deliberately invalid token. Row 4 made a read-only REST read with the verifier App's read token. Row 5 writes one untracked fixture file under statusgen/testdata as authored (no tracked file is edited); it was removed afterwards and the worktree is clean. No forge write was made. gate: model; risk metadata is present and every field reads no (irreversible: no).


By hand: rows 2 to 8 are checked-clean (7 of 8). Row 1 executes cleanly and its tests pass, but its verdict depends on a reading the row does not fix, so it is recorded as check-definition, neither a pass nor an engine failure.

Execution witness (`statusgen verifyrun --brief docs/streams/derived-board/brief-03-reconcile-derivation.md --dry-run`, released statusgen v1.0.31, from the worktree root, throwaway HOME, verifier read token in env for row 4; dry-run wrote nothing to the brief): exit 1, 7 pass, 1 fail of 8.

- row 1: fail (exit=0) — "count 5 is below the expected minimum 14"
- rows 2, 3, 4, 5: pass (exit=0), scored on exit status only
- rows 6, 7, 8: pass (exit=0)

History of the verdict on this brief. The 2026-09-27 Evidence block is headed PASS (8/8 by hand at 9585b4b6cc2e), and the outcome record for that same run (2026-09-27T15:10:38Z) is `blocked`, check-definition, citing #1787: the record and the PASS heading describe one run, read two ways. The 2026-10-01 Evidence block (at 024c87b01aba, landed with #1973) is again headed PASS and post-dates that record, but it has no outcome record of its own and states that it did not run the witness. Neither PASS reflects a change to the check: `git log -p` on the brief shows the Verify table last changed on 2026-09-20 (#1358, rows 4 and 5); row 1 is byte-identical since.

Findings.

1. Row 1 check-definition is unchanged and still blocks the witness gate. The row prints three counts and its Expect (≥ 14) is their sum per its own parenthetical; the witness reads only the last count (5) and scores fail. As authored the row cannot produce a passing witness on any tree. A single summed count, `go test . -run 'Lifecycle|BriefV2|GHFetch' -count=1 -v | grep -c '^--- PASS'`, printed 37 with exit 0 in this pass. Tracked in #1787 and #1909, both open at the time of this run.
2. The engine gap in #1787 is not fixed either. A search of non-test statusgen sources finds no assignment to the lifecycle fold's Witnesses, Approvals, Rulings or IssueLabels inputs (declared at statusgen/lifecycle.go:99-102, read at :182, :232, :281, :285); statusgen/reconcile.go and statusgen/regen.go are byte-identical to the 2026-09-27 record's hashes, and ReviewsAtHead (statusgen/ghfetch.go:169) still has no caller outside its test. Consistent with that, the live run in row 4 derived 0 of 311 briefs as verified, done or blocked. No Verify row catches this, because row 4 also accepts implemented.
3. What did change since the 2026-09-27 record: statusgen/lifecycle.go and statusgen/briefv2.go (coverage-not-released demotion from #1682, stream/NN id keying from #1966; this is why Lifecycle now counts 18 and Demotion 14), statusgen/brieffile.go, statusgen/main.go and statusgen/README.md (README count 5 to 9). None of these wires the four fold inputs or touches row 1. statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/regen.go, statusgen/trustgate.go, the stream spec and graph-repos.yaml are unchanged.
4. No previously failing or held row regressed: rows 3 and 4 (held as could-not-check on 2026-09-24) ran live and are clean; rows 4 and 5 (stale anchors until the 2026-09-20 re-baseline) are clean as re-baselined.

Risk-bearing value enumeration, over the files this brief introduced or changed (statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go and the brief-v2 branch of statusgen/brieffile.go):

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:47
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:54
- perPage = 100 @ statusgen/ghfetch.go:107
- maxPages = 20 @ statusgen/ghfetch.go:108
- status != http.StatusOK (200) @ statusgen/ghfetch.go:115, paired at :175
- uuidV4Re (version nibble 4, variant 8/9/a/b) @ statusgen/briefv2.go:78
- version lower bound, Version < 1 refused @ statusgen/briefv2.go:427; legacy default Version = 1 @ statusgen/briefv2.go:212 and version = 1 @ statusgen/reconcile.go:203, :207
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:121
- reconcileOK = 0, reconcileUsageErr = 2 @ statusgen/reconcile.go:47-48

Ranked by irreversibility: none is irreversible. The tool only reads, and an edit plus a redeploy corrects any of them. The page cap ranks first because exceeding it truncates the witness set without a signal; the fail-closed status guard second because it carries the three-state invariant; the rest are reversible knobs or format validators.

RISK-VALUE: DERIVED — maxPages = 20 @ statusgen/ghfetch.go:108 (with perPage = 100 @ statusgen/ghfetch.go:107) — bounds the list at 2000 PRs so a malformed Link-header loop cannot spin forever. The repository holds 1304 PRs today (read-only search total_count), about 1.53x headroom, down from about 1.6x on 2026-10-01; nothing is truncated now. A full 20th page still returns lookedAt=true with no truncation signal; that is tracked in #1969 (open).

RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:115 (paired at :175) — the literal is the HTTP 200 protocol constant, not a tunable; any other status yields lookedAt=false with the status text. Re-observed live in row 3 (401 gives lookedAt=False, reason "HTTP 401: Bad credentials").

RISK-VALUE: NAMED, NOT DERIVED — version = 1 @ statusgen/reconcile.go:203 (and :207; statusgen/briefv2.go:212) — a reversible default for a brief that carries no version. Whether it should be pinned or reported as could-not-check is a design choice this verifier cannot derive; routed as #1910 (open).

rows_passed=7 rows_total=8

VERIFY: BLOCKED — check-definition: Verify row 1 prints three counts against a single ≥ 14 Expect, so the execution witness scores it fail (7/8) although every test in the three suites passes (18, 14, 5; sum 37); the row is unchanged since the 2026-09-27 block and #1787 is still open with neither of its two parts fixed. Rows 2 to 8 are checked-clean on merged main e1d99484ffd91b649ea45e10a1cecf4ba2a4924b. Status stays implemented.
### Non-implementer verifier re-run — VERIFY: BLOCKED (check-definition; #1787 still reproduces) — 2026-10-07, assay-verifier-app[bot] (on-behalf-of human:ian), merged main 91f04b81ba064394aa121a4940cf11a138b55402

The runner is not the implementer. The worktree was detached at merged main 91f04b81ba064394aa121a4940cf11a138b55402 (fetched 2026-10-07, equal to origin/main). Rows ran under bash exactly as authored, from the repo root, with go run building statusgen from this worktree's source. KUBECONFIG=/dev/null. No cluster or production endpoint was touched. Row 3 made a read-only REST read with a deliberately invalid token. Row 4 made a read-only REST read with the verifier App's read token. No forge write was made. Row 5 writes one untracked fixture file under statusgen/testdata as authored; it was removed afterwards and the worktree is clean. gate: model. Risk metadata is present and every field reads no (irreversible: no).

What changed since the 2026-10-02 run (e1d99484): among the reconcile-path files, only statusgen/brieffile.go and statusgen/main.go changed. The brieffile.go change is a read memo (readDirMemo/readFileMemo) plus a waitingBriefNotice refactor. The main.go change adds missionProblems to --lint and new cluster-pending doc text. statusgen/lifecycle.go, reconcile.go, regen.go, ghfetch.go and briefv2.go are unchanged. The brief's Verify table is unchanged.


Execution witness: non-dry `statusgen verifyrun --brief` with released statusgen v1.0.32, run from the worktree root on a clean tree with the verifier read token in env. Exit 1, 7 pass and 1 fail of 8. Row 1 failed with "count 5 is below the expected minimum 14"; rows 2 to 8 passed. The witness table is attached separately.

By hand, rows 2 to 8 are checked-clean (7 of 8). Row 1 runs cleanly and every test in it passes. Its verdict depends on a reading the row does not fix, so it is recorded as check-definition: neither a pass nor an engine failure.

Does the #1787 blocker still reproduce? Yes.
- A search of non-test statusgen sources finds no assignment to the lifecycle fold's Witnesses, Approvals, Rulings or IssueLabels inputs (declared in statusgen/lifecycle.go LifecycleInput). Both production constructors still build `LifecycleInput{Briefs: idents}`, at statusgen/reconcile.go:88 and statusgen/regen.go:94. ReviewsAtHead (statusgen/ghfetch.go:169) is still called only from ghfetch_test.go.
- The live row-4 run derived 0 of 367 briefs as verified, done or blocked. Compared with the stream README Status cells on the same tree: 102 README-done briefs derive implemented, and 4 derive todo. 9 README-verified briefs derive implemented. All 5 README-blocked briefs derive implemented (2) or todo (3). derived-board/02 is done in its README and derives implemented.
- This contradicts the brief's facts line ("verified/done derivation is the EXISTING code path ... this brief calls it") and its title ("from PRs, witnesses, approvals and rulings"). No Verify row catches it, because row 4 also accepts implemented. assay#1787 is open (last updated 2026-09-27); assay#1909 is open.

Grounding note: the Context files list names a statusgen/testdata/lifecycle fixture directory, and it does not exist. The fixture matrix lives in Go test files instead (lifecycle_test.go, lifecycle_hierarchical_test.go and others). No Verify row names the directory.

Risk-bearing value enumeration (step 1) covered statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go and the brief-v2 branch of statusgen/brieffile.go. The brieffile.go delta since the last run adds no literal.

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:47
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:54
- perPage = 100 @ statusgen/ghfetch.go:107
- maxPages = 20 @ statusgen/ghfetch.go:108
- status != http.StatusOK (200) @ statusgen/ghfetch.go:115, paired at :175
- uuidV4Re (version nibble 4, variant 8/9/a/b) @ statusgen/briefv2.go:78
- Version < 1 refused @ statusgen/briefv2.go:427; legacy default Version = 1 @ statusgen/briefv2.go:212; version = 1 @ statusgen/reconcile.go:203, :207
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:121
- reconcileOK = 0, reconcileUsageErr = 2 @ statusgen/reconcile.go:47-48

Ranked by irreversibility: none of these is irreversible. The tool only reads, and an edit plus a redeploy corrects any of them. The page cap ranks first because exceeding it truncates the witness set without a signal. The fail-closed status guard ranks second because it carries the three-state invariant. The rest are reversible knobs or format validators.

RISK-VALUE: DERIVED — maxPages = 20 @ statusgen/ghfetch.go:108 (with perPage = 100 @ statusgen/ghfetch.go:107) — the cap bounds the list at 2000 PRs so a malformed Link-header loop cannot spin forever. The repository holds 1447 PRs today (read-only search total_count), about 1.38x headroom. That is down from about 1.53x on 2026-10-02 and 1.6x on 2026-10-01, so roughly 550 PRs remain before truncation. Nothing is truncated now. A full 20th page still returns lookedAt=true with no truncation signal, tracked in #1969 (open). At the recent rate of growth this becomes a live defect within weeks.

RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:115 (paired at :175) — the literal is the HTTP 200 protocol constant, not a tunable. Any other status yields lookedAt=false with the status text. Row 3 re-observed this live: a 401 gives lookedAt=False with reason "HTTP 401: Bad credentials".

RISK-VALUE: NAMED, NOT DERIVED — version = 1 @ statusgen/reconcile.go:203 (and :207; statusgen/briefv2.go:212) — a reversible default for a brief that carries no version. Whether it should be pinned or reported as could-not-check is a design choice this verifier cannot derive. Routed as #1910 (open).

rows_passed=7 rows_total=8

VERIFY: BLOCKED — check-definition. Verify row 1 prints three counts against a single ≥ 14 Expect, so the execution witness scores it fail (7/8), although all 37 tests pass (18, 14, 5). The engine gap in #1787 also still reproduces on this main: reconcile never populates the fold's Witnesses, Approvals, Rulings or IssueLabels, and 0 of 367 live cells derive above implemented. Rows 2 to 8 are checked-clean on merged main 91f04b81ba064394aa121a4940cf11a138b55402. Status stays implemented.

Blocker re-confirmed and attached: https://github.com/medici-finance/assay/issues/1787#issuecomment-6037701998. The NAMED, NOT DERIVED value (version = 1 at statusgen/reconcile.go:203) is already routed to https://github.com/medici-finance/assay/issues/1910.

### Non-implementer verifier re-run — VERIFY: FAIL (row 1 check-definition, #1909; #1787 engine gap still reproduces) — 2026-10-11, assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian), merged main bfef0dab238ad5aad468f736d78daa8c4c236dd7

Execution witness from this run (`statusgen verifyrun --brief`, released statusgen v1.0.37, non-dry, from the home root at the attested source; the verifier read token was in env for row 4). Exit 1: 7 pass, 1 fail of 8. Every row is unclassed, so the witness executed all eight on the host.

Verification-Attestation: medici-finance/assay#2558 run=debf67be5106b95ee2d05bec6190eb62fbc51f6b9e90db150276f7334e92c1f7 source=bfef0dab238ad5aad468f736d78daa8c4c236dd7 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=any

Witness per row: row 1 fail (exit=0) with "count 5 is below the expected minimum 14"; rows 2 to 5 pass (exit=0), scored on exit status only; rows 6, 7 and 8 pass (exit=0).

Independent verifier, hand run on merged main at bfef0dab238a. This verifier is not the implementer; the delivering change is PR #1358 (merged f645d2f), the witness the engine itself reports for this brief. The home is a detached worktree at bfef0dab238ad5aad468f736d78daa8c4c236dd7, admitted by `deskdispatch --check-verifier` (attestation above). Rows ran under bash exactly as authored, from the repo root, with go run building statusgen from the home's own source. KUBECONFIG=/dev/null. The hand rows used a throwaway HOME and a TMPDIR in the verifier's scratch directory; the Go build and module caches stayed at the cell's shared cache. No cluster or production endpoint was touched. Row 3 made a read-only GitHub REST read with a deliberately invalid token. Row 4 made a read-only REST read with the verifier App's read token. No forge write was made. Row 5 writes one untracked fixture file under statusgen/testdata as authored. Both the hand run and the witness wrote it; each time it was copied to scratch and removed, and the home holds no file other than this brief edit. Toolchain: go1.27.1 darwin/arm64, git 2.56.0, python3 from Homebrew. gate: model. Risk metadata is present and every field reads no (irreversible: no).

What changed since the 2026-10-07 run (91f04b81ba06). statusgen/reconcile.go changed in two merges. #2441 added a read-only wouldApply form, held rows, exit 3 (reconcileCouldNotCheck) for an --apply that read nothing, and a test seam for the REST client. #2372 dropped the rule that --apply needs --backfill. statusgen/main.go gained the verifyflip verb, the --intake-exits flag and two --lint checks. statusgen/README.md gained 22 lines, so its reconcile count moved from 9 to 11. statusgen/lifecycle.go, ghfetch.go, briefv2.go, brieffile.go and regen.go are unchanged, and so are the stream spec and graph-repos.yaml. The brief's Verify table is unchanged; the only diff to the brief is the 2026-10-07 Evidence block.


By hand, rows 2 to 8 are checked-clean (7 of 8). Row 1 runs cleanly and every test in it passes, but as authored it cannot yield a passing execution witness on any tree. The witness scored it fail in this run, as it did on 2026-10-02 and 2026-10-07.

Does the #1787 blocker still reproduce? Yes.
- Both production constructors still build `LifecycleInput{Briefs: idents}`, at statusgen/reconcile.go:104 and statusgen/regen.go:94. No non-test statusgen source assigns the fold's Witnesses, Approvals, Rulings or IssueLabels inputs.
- ReviewsAtHead (statusgen/ghfetch.go:169) is still called only from ghfetch_test.go.
- The live row-4 run derived 0 of 383 briefs as verified, done or blocked. That contradicts the brief's facts line ("verified/done derivation is the EXISTING code path ... this brief calls it") and its title. No Verify row catches it, because row 4 also accepts implemented.
- #1787 is open (last updated 2026-10-07), and so is #1909 (last updated 2026-10-08).

Grounding note, unchanged: the Context files list names a statusgen/testdata/lifecycle fixture directory, and it does not exist at this commit. The fixture matrix lives in Go test files. No Verify row names the directory.

Risk-bearing value. Step 1 enumerated over statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go and the brief-v2 branch of statusgen/brieffile.go at bfef0dab238a. The reconcile.go changes since the last run add one literal (reconcileCouldNotCheck) and move the version default from line 203 to 250.

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:47
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:54
- perPage = 100 @ statusgen/ghfetch.go:107
- maxPages = 20 @ statusgen/ghfetch.go:108
- status != http.StatusOK (200) @ statusgen/ghfetch.go:115, paired at :175
- uuidV4Re (version nibble 4, variant 8/9/a/b) @ statusgen/briefv2.go:78
- Version < 1 refused @ statusgen/briefv2.go:427; legacy default Version = 1 @ statusgen/briefv2.go:212; version := 1 and version = 1 @ statusgen/reconcile.go:250, :254
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:121
- reconcileOK = 0, reconcileUsageErr = 2 @ statusgen/reconcile.go:56-57; reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:61

Ranked by irreversibility: none of these is irreversible. The tool only reads, except reconcile --apply, which writes only README Status cells in a working tree, so an edit plus a redeploy corrects any of them. The page cap ranks first because going past it truncates the witness set with no signal. The fail-closed status guard ranks second because it carries the three-state invariant. The new exit code ranks third because a scheduled --apply reads it to tell "looked at nothing" from "nothing to write". The rest are reversible knobs or format validators.

RISK-VALUE: DERIVED — maxPages = 20 @ statusgen/ghfetch.go:108 (with perPage = 100 @ statusgen/ghfetch.go:107) — the cap bounds the list at 2000 PRs so a malformed Link-header loop cannot spin forever. The repository holds 1556 PRs today (read-only search total_count), about 1.29x headroom. That is down from 1447 on 2026-10-07 (1.38x), roughly 27 PRs a day, so the remaining 444 PRs run out in about 16 days, near the end of October 2026. Nothing is truncated now. A full 20th page still returns lookedAt=true with no truncation signal, tracked in #1969 (open).

RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:115 (paired at :175) — the literal is the HTTP 200 protocol constant, not a tunable. Any other status yields lookedAt=false with the status text. Row 3 re-observed this live: a 401 gives lookedAt=False with reason "HTTP 401: Bad credentials".

RISK-VALUE: DERIVED — reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:61 — it has to differ from reconcileOK = 0 so that an --apply that read nothing does not exit like one that read and found nothing to write. It also has to differ from reconcileUsageErr = 2 so a caller can tell an unread forge from a bad invocation. 3 is the smallest value distinct from both.

RISK-VALUE: NAMED, NOT DERIVED — version = 1 @ statusgen/reconcile.go:250 (and :254; statusgen/briefv2.go:212) — a reversible default for a brief that carries no version. Whether it should be pinned or reported as could-not-check is a design choice this verifier cannot derive. It is routed as #1910 (open).

rows_passed=7 rows_total=8

**VERIFY: FAIL** — Verify row 1 as authored fails its execution witness ("count 5 is below the expected minimum 14"), although all 37 tests in its three suites pass (18, 14, 5). This is the check-definition defect in #1909. The #1787 engine gap also still reproduces on this main: reconcile never fills the fold's Witnesses, Approvals, Rulings or IssueLabels, and 0 of 383 live cells derive above implemented. Rows 2 to 8 are checked-clean by hand and by the witness on merged main bfef0dab238ad5aad468f736d78daa8c4c236dd7. Status stays implemented.
<!-- appended at rework time (#1787) -->

Rework on `feat/assay--derived-board--03`, covering the #1787 defect.

**The defect.** Both production callers (`reconcile.go`, and the drift comparator in `regen.go`) built `LifecycleInput{Briefs: idents}` and nothing else. The fold's Witnesses, Approvals, Rulings and IssueLabels inputs were therefore always nil, and no live cell derived above `implemented`: 0 of 367 at the 2026-10-07 verify.

**The fix.** New `statusgen/reconcilefold.go` is the single wiring point both callers share. It makes no promotion rule of its own. Each fold input is read by the rule that the state's existing writer already enforces:

- **verified**
  - The latest strict PASS run comes from `flipLatestPass`, which is extracted from verify-gate-close's `flipStampFromEvidence`. It requires the bold marker and Date/Runner rows naming `<login> @ <sha>`.
  - `closeVerifyHeldRefusal` and `closeVerifyFailRefusal` must not refuse it.
  - The Evidence audit must pass (`closureWitnesses`, which is the `verifyrun --check` path).
  - The PASS lines must have been committed by the roster's verifier (`flipProvenance`).
  - The brief version is read at the run's sha (`briefVersionAt`), never copied from the current brief.
  - Coverage must be released (`evaluateCoverage`).
- **gate:model done**: `decideModelFlip`, the auto-flip's own decision. It requires the bound reviewer's approval at the merged head. A could-not-check result is `unknown` and is disclosed.
- **gate:human done**: the anchored Reviewed-cell `human:<name>` stamp. That is the stamp the close writes and that the existing done-row lint requires. Relays and substrings never count.
- **blocked**: one paged open-issues read. PR entries are filtered out. A capped or failed read leaves every brief that links an issue `unknown`.

**Overlay and refusals.**
- The witness overlay applies only over an `implemented` base, which means a merged PR.
- Every input that could not be read is listed in the JSON `unread` field, and `--apply` refuses with exit 3 while that list is non-empty.
- `--offline` keeps every map nil (row 2 is unchanged).

**Drift comparator.** Its join was blind on brief-v2 hierarchical ids. Both sides now key on `canonicalBriefKey`/`briefStreamNum`.

**Verify table.**
- Row 1 is re-authored to per-suite floors.
- Row 9 asserts the fixture `done` path and the live `blocked` path. It does not assert a live `done` (see row 9's Expect: no recorded Evidence on the tree meets the flip owner's rule today).
- The table gains a `Class` column. Every row stays the runner-executed `check` it was by default; row 9 (production `reconcile` end to end, tree plus forge) carries `+flow`, and new row 10 carries `+mutation`. Row 10 runs the fold's mutation set (`statusgen/reconcilefold-mutations.json`, 18 guard removals plus a positive control) through the existing `muhar` harness.

Fail-first (clause 9). Each guard was removed in turn, and the named test went red. The first failing line of each:

```
anchored human stamp ............ TestHumanSignoffAnchored: humanSignoff("2026-10-05 superhuman:x") = "human:x", want ""
held-row refusal ................ TestFoldHeldRowNoWitness: cell = "verified", want implemented
verifier provenance ............. TestFoldImplementerPassNoWitness: cell = "done", want implemented
version read at the run's sha ... TestFoldStaleVersionUnknown: cell = "done", want unknown
closure audit ................... TestFoldRefusedAuditNoWitness: cell = "done", want implemented
approval unchecked -> unknown ... TestFoldModelUncheckedUnknown: cell = "verified", want unknown
at-head check (isDone) .......... TestLifecycleDemotionApprovalNotAtHead: got "done"
gate check (isDone) ............. TestLifecycleDemotionModelGateRuling: got "done"
merged-PR overlay requirement ... TestFoldUnmergedWitnessUnknown: cell = "verified", want unknown
ListPRs merged check ............ TestFoldUnmergedWitnessUnknown: cell = "done", want unknown
PR entries filtered from issues . TestFoldIssuePRsFiltered: cell = "blocked", want todo
issues paging ................... TestFoldIssuesPaged: cell = "unknown", want blocked
page cap is a truncated read .... TestFoldIssuesCapUnknown: cell = "todo", want unknown
failed labels read -> unknown ... TestFoldIssuesFailUnknown: cell = "todo", want unknown
--apply refuses on unread ....... TestFoldIssuesFailUnknown: --apply exit 0, want 3
apply writes witnessed rows ..... TestFoldApplyWritesWitnessed: applied=[]
```

Implementer runs (the independent verifier re-runs all rows):


### Non-implementer verifier re-run — VERIFY: BLOCKED (rows 3, 4 and the live half of row 9 could-not-check under an offline-only dispatch envelope) — 2026-10-15, assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk), merged main 44054ca3756857c34eb818601a4ddcb19a7b4da5

Independent verifier, hand run on merged main at 44054ca3756857c34eb818601a4ddcb19a7b4da5. This verifier is not the implementer. Delivering changes: PR #199 (original engine, merged a5cbb2212) and PR #2472 (the #1787 fold wiring, merged 8471d921a). PR #2456 (merged 18530134c) later grew the fold mutation set. The home is a detached worktree at the source, admitted by `deskdispatch --check-verifier` (attestation below).

Grounding, written before reading any diff or test: the merged work should give a green Lifecycle suite (floor 20), BriefV2 suite (floor 14), GHFetch suite (floor 5) and Demotion suite (floor 3). The offline reconcile run should render every pr-source cell unknown. The v2 lint fixture should print the eligibility could-not-check NOTICE with rc=0. The README should name the verb. The four brief files should be free of GraphQL. The fold fixture test should pass, and every fold guard mutation should be caught. Rows 3 and 4, and half (b) of row 9, need a live GitHub REST read.

Environment. The dispatch for this run is offline-only: no external endpoint and no network write. So no row contacted GitHub, a cluster or a production endpoint. KUBECONFIG=/dev/null, GITHUB_TOKEN and GH_TOKEN unset, GOPROXY=off, GOTOOLCHAIN=local. HOME, TMPDIR and GOCACHE pointed at a scratch directory outside the home. The Go module cache was the cell's shared cache, read without downloads. Rows ran under bash exactly as authored, from the repo root, with go run building statusgen from the home's own source. Row 5 writes an untracked fixture into the tree, so it ran in a no-hardlinks scratch clone checked out at the same source sha. The home holds no file other than this Evidence edit. The first row-1 invocation carried a stray GOFLAGS=-mod=mod from the scratch env file. It printed the same `suites-at-floor=3`, and it was re-run without the flag. The run recorded below is that clean re-run, and the home stayed clean. Toolchain: go1.27.2 darwin/arm64, git 2.56.0, python3. gate: model. Risk metadata is present and every field reads no (irreversible: no).


Rows 1, 2, 5, 6, 7 and 8 are checked-clean (6 rows). Row 10 is checked-clean on everything its Expect explains, but its exact count literal is stale (36 vs 34), so its Expect should become a floor or the current count. Rows 3 and 4 are could-not-check, and so is row 9 as a whole: half (a) is clean and half (b) could not be read. No row is checked-failed.

Reviewer question (1), observed in the source this run. The PR list read caps at maxPages = 20 pages of 100. When the 20th page is full, fetchAllPulls returns lookedAt=true with no truncation signal (statusgen/ghfetch.go:109-127). A brief whose only trailer PR sits past the cap would render todo while the run claims it looked. The open-issues read in the fold handles the same cap fail-closed: lookedAt=false with a reason (statusgen/reconcilefold.go:348). The prior run's Evidence ties this to #1969; its status was not re-read in this offline run.

Risk-bearing value. Step 1 enumerated literals over statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go and statusgen/reconcilefold.go at 44054ca37565:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:47
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:54
- perPage = 100 @ statusgen/ghfetch.go:107; maxPages = 20 @ statusgen/ghfetch.go:108
- status != http.StatusOK @ statusgen/ghfetch.go:115 and :177; status != 200 @ statusgen/reconcilefold.go:329
- reviews per_page=100 @ statusgen/ghfetch.go:172
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:141
- uuidV4Re (version nibble 4, variant 8/9/a/b) @ statusgen/briefv2.go:79
- Version < 1 refused @ statusgen/briefv2.go:424; legacy default Version = 1 @ statusgen/briefv2.go:209 and statusgen/reconcilefold.go:88
- reconcileOK = 0 @ statusgen/reconcile.go:76, reconcileUsageErr = 2 @ :77, reconcileCouldNotCheck = 3 @ :81
- openIssuePages = 20 @ statusgen/reconcilefold.go:310 (perPage = 100 @ :321)

Ranked by irreversibility: none of these is irreversible. The tool only reads, except reconcile --apply, which writes only README Status cells in a working tree, so an edit plus a redeploy undoes any of them. The PR page cap ranks first, because reaching it truncates the witness set while lookedAt stays true. The success-status guard ranks second, because it carries the three-state invariant. The issues page cap ranks third. The could-not-check exit code ranks fourth. The label set, the version bound and the uuid shape are validators that match their stated sources. The timeout and the API base are reversible knobs.

rows_passed=7 rows_total=10 (rows 1, 2, 5, 6, 7, 8 and 10; row 10 carries a stale-literal note; rows 3, 4 and 9 could-not-check)

**VERIFY: BLOCKED** — 7 of 10 rows checked-clean on merged main 44054ca3756857c34eb818601a4ddcb19a7b4da5, 0 checked-failed. Rows 3, 4 and the live half (b) of row 9 need a read-only GitHub REST read, which this offline-only dispatch does not permit, so they are could-not-check. Row 10's exact-count literal is stale (36 caught vs the 34 it names; check-definition), with every guard and the control caught. Status stays implemented.

RISK-VALUE: NAMED, NOT DERIVED — maxPages = 20 @ statusgen/ghfetch.go:108 (perPage = 100 @ statusgen/ghfetch.go:107) — the cap is right only while the repository holds fewer than 2000 PRs, because a full 20th page returns lookedAt=true with no truncation signal. Offline lower bound: 1533 distinct merged PR numbers on main at the source sha, which leaves at most 467 PRs (about 1.30x) of headroom. The exact total, which also counts open and closed-unmerged PRs, needs a live read that this offline run could not make
RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:115 (paired at :177; status != 200 @ statusgen/reconcilefold.go:329) — 200 is the HTTP success constant, not a tunable. Any other status returns lookedAt=false with the status text, which is the brief's three-state ground rule (a negative is printed only with evidence that the tool looked)
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:310 — reaching the cap with a full last page returns lookedAt=false with a reason (statusgen/reconcilefold.go:348). So a value that is too small degrades every linked brief to unknown, never to a false todo, and the value is fail-closed at any repository size
RISK-VALUE: DERIVED — reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:81 — it must differ from reconcileOK = 0 (:76), so an --apply that read nothing does not exit like a clean run, and from reconcileUsageErr = 2 (:77), so a caller can tell an unread forge from a bad invocation. 3 is the smallest value distinct from both
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:141 — identical to the blocked row of the stream spec §2 derivation table (docs/streams/derived-board/spec.md line 25)
RISK-VALUE: NAMED, NOT DERIVED — Version = 1 @ statusgen/briefv2.go:209 (and statusgen/reconcilefold.go:88) — a reversible default for a brief that carries no version. Whether to pin it or report it as could-not-check is a design choice this verifier cannot derive (#1910 in the prior run)

Verification-Attestation: medici-finance/assay#2996 run=67cbc979f2ede4e369c7894e4afc112c9b602fcd20f7e211f9479b90850f8f7b source=44054ca3756857c34eb818601a4ddcb19a7b4da5 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=any

### Non-implementer verifier re-run — VERIFY: BLOCKED (rows 3, 4 and 9 could-not-check network-off) — 2026-10-21, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 443a26a3f019251987504f73929ac422c6c63cb4

Independent verifier, not the implementer, on merged main at 443a26a3f019251987504f73929ac422c6c63cb4. The home is a detached worktree at that source, admitted by `deskdispatch --check-verifier` (attestation below); the home holds no file other than this Evidence edit.

Environment. Every credited row ran inside the local assay-verify:go1.27-py container started with `--network none` (go1.27.2 linux/arm64, Python 3.13.5), over a no-hardlinks scratch clone checked out at the source sha (row 5 writes an untracked fixture, row 10 mutates sources). GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null; the Go module cache was prefetched into a fresh scratch dir before the run and mounted in. Each row ran under bash exactly as authored from the repo root. The first container pass ran without a trust roster: row 5 then printed "LINT: REFUSED configuration" and `rc=1` (lint exit 5), an environment gap, not a code result. Row 5 was re-run in the same network-off container with the operator roster mounted read-only, and that run is the one recorded. Rows 3, 4 and 9 were also re-run network-off with the roster mounted; results matched the first pass. gate: model; risk metadata present, every field no (irreversible: no).


Supplemental, no row credit. Rows 3, 4 and 9 were also run verbatim on the host (darwin/arm64) against the live forge, read-only, row 3 with GITHUB_TOKEN=invalid and rows 4 and 9 with the verifier App's read token: row 3 exit 0 `ok` (reason begins "HTTP 401"), row 4 exit 0 `implemented`, row 9 exit 0 `fold-wired`. These are diagnostic: they show the three rows would pass in an online read-only lane, but a host run is not network-off evidence and earns none of the rows.

Reviewer question (1). The PR page cap flagged by the 2026-10-15 run is fixed at this source: fetchAllPulls walks to fetchAllPullsMaxPages = 1000 pages and, if still full, returns lookedAt=false with "not provably complete" (statusgen/ghfetch.go:138), so a truncated walk is no longer printed as complete. No input combination found this run prints a negative with lookedAt=true.

Risk-bearing value. Trigger: none fires (risk present, all fields no, irreversible: no, no risk-classed path); the enumeration is recorded anyway. Step 1, literals over statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go and statusgen/reconcilefold.go at this source:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:47
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:54
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:105; perPage = 100 @ statusgen/ghfetch.go:119
- status != http.StatusOK @ statusgen/ghfetch.go:126 and :195; status != 200 @ statusgen/reconcilefold.go:331
- reviews per_page=100 @ statusgen/ghfetch.go:190 (ReviewsAtHead, not called by the fold)
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:147
- uuidV4Re @ statusgen/briefv2.go:79; Version < 1 refused @ statusgen/briefv2.go:433; default Version = 1 @ statusgen/briefv2.go:218 and statusgen/reconcilefold.go:89
- openIssuePages = 20 @ statusgen/reconcilefold.go:312
- reconcileOK = 0 @ statusgen/reconcile.go:76, reconcileUsageErr = 2 @ :77, reconcileCouldNotCheck = 3 @ :81

Ranking: none is irreversible; the tool reads, and reconcile --apply writes only README Status cells in a working tree, so an edit and a redeploy undo any of them. Highest: the PR page cap and page size (they bound the witness set), then the success-status guards (the three-state invariant), then the issues page cap; the timeout and API base are reversible knobs.

rows_passed=7 rows_total=10 (rows 1, 2, 5, 6, 7, 8, 10 checked-clean network-off; rows 3, 4, 9 could-not-check; 0 checked-failed)

**VERIFY: BLOCKED** — 7 of 10 rows checked-clean network-off on merged main 443a26a3f019251987504f73929ac422c6c63cb4, 0 checked-failed. Rows 3, 4 and 9 need a read-only GitHub REST read, which a network-off run cannot make, so they are could-not-check (blocker: #4173); supplemental host runs of all three met their Expect but earn no credit. Status stays implemented.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:119 — 100 is the GitHub REST maximum per_page for the pulls list, so it minimises calls (the brief's one-list-call-per-repo rule); a smaller value only costs calls, and completeness is decided by a short page, not by the size
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:105 — a non-termination bound, not a size limit: 100,000 pulls at 100 a page, and reaching it returns lookedAt=false (statusgen/ghfetch.go:138), so any value is fail-closed; too small degrades to unknown, never to a false todo
RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:126 (paired at :195; status != 200 @ statusgen/reconcilefold.go:331) — 200 is the HTTP success constant; any other status returns lookedAt=false with the status text, the brief's three-state ground rule
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:312 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:350), so the value is fail-closed at any repository size
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:147 — identical to the blocked row of the stream spec §2 derivation table (docs/streams/derived-board/spec.md line 25)

Verification-Attestation: medici-finance/assay#3935 run=1fb99e81fdbdd268bcb89aab2de04ca313ec6129120e9c12bb409505e8412fd5 source=443a26a3f019251987504f73929ac422c6c63cb4 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier re-run — VERIFY: BLOCKED (row 4 could-not-run on the 10m row timeout; row 9 exit 1 not attributable to the delivered code) — 2026-10-27, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main b1d3c0a44a01a8fbf65f030c5e08a1e520037e07

Independent verifier, not the implementer, on merged main at b1d3c0a44a01a8fbf65f030c5e08a1e520037e07. The home is a detached worktree at that source, admitted by `deskdispatch --check-verifier` (attestation below). After the run the home holds no file other than this Evidence edit: the fixture that row 5 writes (statusgen/testdata/tmp-v2.md) was removed.

Environment. This run was online and read-only against the live forge. Every row ran on the host (go1.27.2 darwin/arm64, Python 3.15.0) under `statusgen verifyrun --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341`. That base is the parent of 8471d921ab93 (#2472), the merge that wired the fold's four inputs. verifyrun was given the verifier App's read token as GITHUB_TOKEN. The run also set GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-trimpath and KUBECONFIG=/dev/null, and used the real Go module and build caches. One deviation from the dispatch: it asked for the Go rows to run under a throwaway HOME holding only the trust roster. verifyrun's pre-work admission mints the verifier App token, and under that HOME it refused before any row ran ("pre-work verifier admission failed; no Verify rows executed … cannot mint the verifier App installation token"). The credentialed run was therefore made under the operator's normal HOME, and no App credential was copied into the throwaway HOME. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#4639 run=db41612c6014e821bc7095fe3c3d6efc63c0e236a9806a61aa645eacf05608db source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 3, 5, 6, 7, 8 and 10 pass. Row 4 is could-not-run: verifyrun stopped it at its default 10m row timeout. Row 9 exited 1 at head. verifyrun keeps only a digest of the output, so the failing assertion was not captured. Row 9's fail-first base run is red (rc=1) at 51e4a86cb49c, before the fold inputs were wired, as expected.

Cause, as far as it can be established. At this source, reconcile no longer reads only the paged pull list. While it classifies delivery witnesses it also reads the file list and shape of each candidate PR (statusgen/briefevidence.go:22 and :38, from ca5f26658, 2026-10-20). One supplemental, unbounded run of row 4's reconcile command took 839 s and moved the verifier App's core REST counter from 24 to 2,493, about 2,469 calls against a shared hourly quota of 5,000. Row 4 therefore cannot finish within a 10m row timeout. Row 9 runs the same reconcile right after row 4, on the same hourly quota. When a per-PR read fails, it lands in `unread` and the brief is held `unknown` (statusgen/briefauthoring.go:363-370), and row 9 asserts `not d.get('unread')`. So a rate-limited or contended read gives exactly an exit 1 with nothing wrong in the derivation. This explanation is likely but not proven, so row 9 is not counted as an observed failure of the delivered behaviour. It also conflicts with the brief's fact "Rate limits: one list call per repo per run, paged; never per-brief calls". The per-PR reads arrived after this brief was delivered. They are recorded as this re-run's blocker on #4173 (https://github.com/medici-finance/assay/issues/4173#issuecomment-6455322098), which tracks rows 4 and 9 of this brief. This online run did not hit the network-off cause #4173 was opened for. #4173 now tracks both causes, and the outcome record names it.

Supplemental, no row credit. The same reconcile command, run once more with no timeout after the quota window reset, returned lookedAt=true with no `unread` entry over 570 briefs (todo 274, implemented 265, unknown 13, blocked 9, in-progress 9):

- `assay:assay:derived-board:02` is `implemented` with witness "PR #80 (merged c93ae91)", which is row 4's Expect.
- Nine briefs derive `blocked` from a linked issue label, which is row 9 half (b)'s Expect.
- Row 9 half (a), run on its own, printed `--- PASS: TestFoldWiresAllInputs` and `ok`.

These are diagnostics only: they show that rows 4 and 9 meet their Expect when given time and quota, and they earn no row.

Reviewer question (1). No input found prints a negative with lookedAt=true:

- A pull list still returning full pages at fetchAllPullsMaxPages returns lookedAt=false, "not provably complete" (statusgen/ghfetch.go:140).
- The open-issues cap returns lookedAt=false (statusgen/reconcilefold.go:350).
- A failed per-PR shape read makes the brief undecided, held `unknown` with the reason (statusgen/briefauthoring.go:363-370), never `todo`.

Reviewer question (2). deriveOne applies its rules in this order, which is the precedence of the derivation table in docs/streams/derived-board/spec.md §2:

1. lookedAt=false gives `unknown` with the reason.
2. A latest merge gives `implemented`, an open PR gives `in-progress`, and otherwise the brief is `todo`, citing the search.
3. Undecided gives `unknown`.
4. The witness overlay gives `verified` and then `done`. A stale version or missing coverage demotes to `unknown`.
5. `blocked` overlays only `in-progress` or `todo`.

Risk-bearing value. Trigger: none fires (risk is present, every field is no, irreversible: no, and no path is risk-classed). The enumeration is recorded anyway. Step 1, literals in statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go and statusgen/reconcilefold.go at this source:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:56
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107; perPage = 100 @ statusgen/ghfetch.go:121
- status != http.StatusOK @ statusgen/ghfetch.go:128 and :197; status != 200 @ statusgen/reconcilefold.go:331
- reviews per_page=100 @ statusgen/ghfetch.go:192
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:79; Version < 1 refused @ statusgen/briefv2.go:433; default Version = 1 @ statusgen/briefv2.go:218 and statusgen/reconcilefold.go:89
- openIssuePages = 20 @ statusgen/reconcilefold.go:312; perPage = 100 @ statusgen/reconcilefold.go:323
- reconcileOK = 0 @ statusgen/reconcile.go:76, reconcileUsageErr = 2 @ :77, reconcileCouldNotCheck = 3 @ :81

Ranking. None of these is irreversible. The tool only reads, and `reconcile --apply` writes only the README Status cells in a working tree, so an edit and a redeploy undo any of them. Highest is the PR page cap and page size, because they bound the witness set. Next are the success-status guards, which hold the three-state invariant, and then the issues page cap. The timeout and the API base are reversible knobs.

rows_passed=8 rows_total=10 (rows 1, 2, 3, 5, 6, 7, 8 and 10 pass; row 4 could-not-run on the 10m row timeout; row 9 exit 1, cause not captured; 0 attributed failures of the delivered behaviour)

**VERIFY: BLOCKED** — On merged main b1d3c0a44a01a8fbf65f030c5e08a1e520037e07, 8 of 10 rows pass in an online read-only run. Row 4 could-not-run on verifyrun's 10m row timeout. Row 9 exited 1, most likely from read contention on the shared quota after row 4, with the output not captured. At this source a live reconcile makes about 2,469 per-PR REST calls and runs for about 14 minutes, which these two rows cannot fit. Supplemental unbounded runs met both rows' Expect but earn no credit. Status stays implemented.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:121 — 100 is the GitHub REST maximum per_page for the pulls list, so it uses the fewest list calls. A smaller value only costs calls, because completeness is decided by a short page, not by the page size.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107 — a non-termination bound, not a size limit: 100,000 pulls at 100 a page. Reaching it returns lookedAt=false (statusgen/ghfetch.go:140), so any value fails closed; a value too small degrades to unknown, never to a false todo.
RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:128 (paired at :197; status != 200 @ statusgen/reconcilefold.go:331) — 200 is the HTTP success constant. Any other status returns lookedAt=false with the status text, the brief's three-state ground rule.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:312 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:350), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — identical to the blocked row of the derivation table in the stream spec §2 (docs/streams/derived-board/spec.md line 25).
### Non-implementer verifier re-run — VERIFY: BLOCKED (rows 4 and 9 could-not-run: the admitted row environment removes the read token both rows need) — 2026-10-29, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 58dc6f6db2add8a4ed5e7eb46ae9e394ec12ec81

Independent verifier, not the implementer, on merged main at 58dc6f6db2add8a4ed5e7eb46ae9e394ec12ec81. The home is a detached worktree at that source, admitted by `deskdispatch --check-verifier` before any row and again after this Evidence edit (attestation below). After the run the home holds no file other than this Evidence edit: the fixture row 5 writes (statusgen/testdata/tmp-v2.md) was removed.

Environment. Online, read-only against the live forge. Every row ran on the host (darwin/arm64; no row is check:ci, so no container bracket applies) under `statusgen verifyrun --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --timeout 30m` (installed statusgen v1.0.65). The base is the parent of 8471d921ab93 (#2472), the merge that wired the fold's four inputs. The per-row limit was raised from the 10m default to 30m because the 2026-10-27 run lost row 4 to that default; no Command was changed. The verifier App's read token was exported as GITHUB_TOKEN, with GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-trimpath and KUBECONFIG=/dev/null. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#4860 run=f27bd80ddebcf74ed80f09ea495bcdbbe120ef58eb6a9b759bd8992b4eda3f72 source=58dc6f6db2add8a4ed5e7eb46ae9e394ec12ec81 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 3, 5, 6, 7, 8 and 10 pass. Rows 4 and 9 exited 1 under verifyrun; row 9's fail-first base run is red (rc=1) at 51e4a86cb49c, as expected before the fold was wired. Rows 4 and 9 are counted could-not-run, not as failures of the delivered behaviour, for the reason below.

Cause, established. Since cb5138d7a (2026-10-27) an admitted verifyrun row inherits no forge credential: admittedRowEnv drops GH_TOKEN, GITHUB_TOKEN and their enterprise twins from every row's environment (statusgen/verifieradmission.go:158 and :194). Rows 4 and 9 both say they need a read token in env, so under the admitted runner they run unauthenticated. The whole ten-row run plus its base run moved the verifier App's core REST counter by only 208 calls, where one authenticated reconcile at this source makes well over a thousand, which fits a run whose reads never used the App token. A supplemental run of row 4's reconcile with GITHUB_TOKEN and GH_TOKEN unset (no row credit) read the pull list (lookedAt true) but every per-PR delivery read came back HTTP 429 (812 such could-not-check notices), so `assay:assay:derived-board:02` derived `unknown` ("could-not-check whether PR #80 implemented derived-board/02 (HTTP 429 …)"). That is exactly an exit 1 for row 4's assertion and for row 9's `not d.get('unread')`, with nothing wrong in the derivation: the engine held the cell unknown rather than printing a negative. Recorded as this re-run's blocker on #4173, which tracks rows 3, 4 and 9 of this brief and the online read-only lane they need. The repair is either a sanctioned read-credential lane for admitted rows or a reviewed re-authoring of rows 4 and 9 to pass the token by `--token-file`; neither is made here.

Supplemental, no row credit. Row 4's reconcile command run once by hand with the verifier App's read token in env (17m41s wall clock) returned lookedAt=true with no `unread` entry over 574 briefs (todo 270, implemented 267, unknown 19, blocked 9, in-progress 9):

- `assay:assay:derived-board:02` is `implemented` with witness "PR #80 (merged c93ae91)", which is row 4's Expect.
- Nine briefs derive `blocked` from a linked issue label, which is row 9 half (b)'s Expect.
- Row 9 half (a), run on its own, printed `--- PASS: TestFoldWiresAllInputs` and `ok`.

These show rows 4 and 9 meet their Expect when the run holds a read token; they earn no row.

Reviewer question (1). No input found prints a negative without lookedAt=true. A pull list still returning full pages at fetchAllPullsMaxPages returns lookedAt=false, "not provably complete" (statusgen/ghfetch.go:140). The open-issues cap returns lookedAt=false (statusgen/reconcilefold.go:350). A failed per-PR delivery read makes the brief undecided and held `unknown` with the reason (statusgen/briefauthoring.go:363-370), never `todo` — this run's token-less supplemental shows that path live, with HTTP 429 on every per-PR read and no `todo` produced on its account.

Reviewer question (2). deriveOne (statusgen/lifecycle.go:188) applies: lookedAt=false gives `unknown` with the reason; else a latest merge gives `implemented`, an open PR `in-progress`, otherwise `todo` citing the search; Undecided gives `unknown`; the witness overlay gives `verified` then `done`, a stale version or unreleased coverage demotes to `unknown`; `blocked` overlays only `in-progress` or `todo`. That is the precedence of the derivation table in docs/streams/derived-board/spec.md §2.

Risk-bearing value. Trigger: none fires (risk is present, every field is no, irreversible: no, no risk-classed path). Enumeration recorded anyway, over statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go and statusgen/reconcilefold.go at this source, every line re-read here:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:56
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107; perPage = 100 @ statusgen/ghfetch.go:121
- status != http.StatusOK @ statusgen/ghfetch.go:128 and :197; status != 200 @ statusgen/reconcilefold.go:331
- reviews per_page=100 @ statusgen/ghfetch.go:192
- blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:79; Version < 1 refused @ statusgen/briefv2.go:433; default Version = 1 @ statusgen/briefv2.go:218 and statusgen/reconcilefold.go:89
- openIssuePages = 20 @ statusgen/reconcilefold.go:312; perPage = 100 @ statusgen/reconcilefold.go:323
- reconcileOK = 0 @ statusgen/reconcile.go:76, reconcileUsageErr = 2 @ :77, reconcileCouldNotCheck = 3 @ :81

Ranking. None is irreversible: the tool only reads, and `reconcile --apply` writes only README Status cells in a working tree, so an edit and a redeploy undo any of them. Highest are the PR page cap and page size (they bound the witness set), then the success-status guards (the three-state invariant), then the issues page cap; the timeout and API base are reversible knobs.

rows_passed=8 rows_total=10 (rows 1, 2, 3, 5, 6, 7, 8 and 10 pass; rows 4 and 9 could-not-run: the admitted row environment removes the read token both declare they need; 0 attributed failures of the delivered behaviour)

**VERIFY: BLOCKED** — On merged main 58dc6f6db2add8a4ed5e7eb46ae9e394ec12ec81, 8 of 10 rows pass in an online read-only run. Rows 4 and 9 exited 1 because admitted verifyrun rows drop GITHUB_TOKEN (since cb5138d7a), so their live reads run unauthenticated and the per-PR reads are refused HTTP 429; a supplemental authenticated run met both rows' Expect but earns no credit. Blocker: environment, #4173. Status stays implemented.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:121 — 100 is the GitHub REST maximum per_page for the pulls list, so it uses the fewest list calls; completeness is decided by a short page, not by the page size, so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107 — a non-termination bound (100,000 pulls at 100 a page), not a size limit; reaching it returns lookedAt=false (statusgen/ghfetch.go:140), so any value fails closed.
RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:128 (paired at :197; status != 200 @ statusgen/reconcilefold.go:331) — 200 is the HTTP success constant; any other status returns lookedAt=false with the status text, the brief's three-state ground rule.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:312 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:350), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — identical to the blocked row of the derivation table in docs/streams/derived-board/spec.md §2.

### Non-implementer verifier re-run — VERIFY: BLOCKED (rows 4 and 9 could-not-run: the admitted row environment holds no read token, and both rows need one) — 2026-10-30, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main c887e24dd9521953b29d79414f95bc3757029719

Independent verifier, not the implementer, on merged main at c887e24dd9521953b29d79414f95bc3757029719. The home is a detached worktree at that source, admitted by `deskdispatch --check-verifier` before any row and again after this Evidence edit (attestation below). The fixture row 5 writes (statusgen/testdata/tmp-v2.md) was removed after the run, so the home holds only this Evidence edit.

Environment. Online, read-only against the live forge. Every row ran on the host (darwin/arm64, go1.27.2; no row is check:ci, so no container bracket applies) under `statusgen verifyrun --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --timeout 30m` (installed statusgen v1.0.67). The base is the parent of 8471d921ab93 (#2472), the merge that wired the fold's four inputs. No Command was changed. The verifier App's read token was exported as GITHUB_TOKEN to the invoking process, with GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-trimpath and KUBECONFIG=/dev/null. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#5052 run=d1fb126346e6d7e3c5bb40efe024fb622f8ee8f987f735123aa18050ebbf51fb source=c887e24dd9521953b29d79414f95bc3757029719 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 3, 5, 6, 7, 8 and 10 pass. Rows 4 and 9 exited 1 under verifyrun, and `verifyrun --check` reports 8 pass, 2 fail. They are counted could-not-run, not as failures of the delivered behaviour, for the reason below. Row 9's fail-first base run is red (rc=1) at 51e4a86cb49c, but that base run had no read token either, so its red does not show the row discriminates.

The output digests were compared with the sha256 of the expected text, and these match: row 1 `suites-at-floor=3`, row 2 `ok`, row 10 `Totals: 36 caught, 0 NOT CAUGHT, 0 could-not-mutate.` Rows 6 and 7 hash to the counts 16 and 15, which meet their floors of 3 and 1. Rows 3 and 5 carry extra stderr, so their digests were not decoded; the supplemental runs below cover those Expect cells.

Cause. An admitted verifyrun row drops GH_TOKEN, GITHUB_TOKEN and their enterprise twins (statusgen/verifieradmission.go:146 and :194), and since 5e2cc2848 statusgen started inside such a row also refuses to fall back to a stored forge login. Rows 4 and 9 both say they need a read token in env, and neither command supplies one. The cause is unchanged from the 2026-10-29 run, and blocker #4173 is still open. The repair is either a sanctioned read-credential lane for admitted rows or a reviewed re-authoring of rows 4 and 9; neither is made here.

Supplemental, no row credit, all at this source:

- Row 4's reconcile with GITHUB_TOKEN and GH_TOKEN unset (157 s): lookedAt=true with 877 `unread` entries across 581 briefs. stderr holds 822 HTTP 429 and 40 HTTP 403 lines, and the `unread` entries sampled also carry the stored-login refusal. `assay:assay:derived-board:02` derives `unknown` ("could-not-check whether PR #80 implemented derived-board/02 (HTTP 429 …)"). That is the exit 1 of row 4's assertion and of row 9's `not d.get('unread')`. The engine held the cell unknown rather than printing a negative.
- The same reconcile with the verifier App's read token in env (1021 s, about 930 core REST calls): lookedAt=true with no `unread` entry across 581 briefs (todo 276, implemented 269, unknown 20, in-progress 10, blocked 6). `assay:assay:derived-board:02` is `implemented` with witness "PR #80 (merged c93ae91)", which is row 4's Expect. Six briefs derive `blocked` from a linked issue label, which is row 9 half (b)'s Expect.
- Row 9 half (a), run on its own, printed `--- PASS: TestFoldWiresAllInputs` and `ok`.
- Row 3's reconcile printed lookedAt=False with reason "HTTP 401: Bad credentials", so this pass came from the auth failure and not a transport error (the weakness #4173 names in row 3's assertion).
- Row 5's lint exited rc=0 and printed `[eligibility-could-not-check] demo/01: held by rec:ingest/06`.
- Suite counts behind row 1: Lifecycle 21 (floor 20), BriefV2 14 (floor 14), GHFetch 5 (floor 5). BriefV2 and GHFetch sit exactly at their floors.

These show rows 4 and 9 meet their Expect when the run holds a read token; they earn no row.

Reviewer question (1). No input found prints a negative without lookedAt=true. A pull list still returning full pages at fetchAllPullsMaxPages returns lookedAt=false, "not provably complete" (statusgen/ghfetch.go:140). The open-issues cap returns lookedAt=false (statusgen/reconcilefold.go:350). A failed per-PR delivery read makes the brief undecided and held `unknown` with the reason (statusgen/briefauthoring.go:365-370), never `todo`; the token-less supplemental above shows that path live.

Reviewer question (2). deriveOne (statusgen/lifecycle.go:188) applies: lookedAt=false gives `unknown` with the reason; else a latest merge gives `implemented`, an open PR `in-progress`, otherwise `todo` citing the search; Undecided gives `unknown`; the witness overlay gives `verified` then `done`, a stale version or unreleased coverage demotes to `unknown`; `blocked` overlays only `in-progress` or `todo`. The precedence read here matches the derivation table in docs/streams/derived-board/spec.md §2.

Open against this brief's facts, recorded and not scored: the brief states "Rate limits: one list call per repo per run, paged; never per-brief calls", while a live reconcile at this source makes per-PR reads (about 930 core calls here). This is already on #4173.

Risk-bearing value. Trigger: none fires (risk is present, every field is no, irreversible: no, no risk-classed path). Enumeration recorded anyway, over statusgen/ghfetch.go, statusgen/reconcile.go, statusgen/lifecycle.go, statusgen/briefv2.go and statusgen/reconcilefold.go at this source, every line re-read here:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:56
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107; perPage = 100 @ statusgen/ghfetch.go:121
- status != http.StatusOK @ statusgen/ghfetch.go:128 and :197; status != 200 @ statusgen/reconcilefold.go:331
- reviews per_page=100 @ statusgen/ghfetch.go:192
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:79; Version < 1 refused @ statusgen/briefv2.go:433; default Version = 1 @ statusgen/briefv2.go:218 and statusgen/reconcilefold.go:89
- openIssuePages = 20 @ statusgen/reconcilefold.go:312; perPage = 100 @ statusgen/reconcilefold.go:323
- reconcileOK = 0 @ statusgen/reconcile.go:76, reconcileUsageErr = 2 @ :77, reconcileCouldNotCheck = 3 @ :81

Ranking. None is irreversible: the tool only reads, and `reconcile --apply` writes only README Status cells in a working tree, so an edit and a redeploy undo any of them. Highest are the PR page cap and page size (they bound the witness set), then the success-status guards (the three-state invariant), then the issues page cap; the timeout and API base are reversible knobs.

rows_passed=8 rows_total=10 (rows 1, 2, 3, 5, 6, 7, 8 and 10 pass; rows 4 and 9 could-not-run: the admitted row environment removes the read token both declare they need; 0 attributed failures of the delivered behaviour)

**VERIFY: BLOCKED** — On merged main c887e24dd9521953b29d79414f95bc3757029719, 8 of 10 rows pass in an online read-only run. Rows 4 and 9 exited 1 because admitted verifyrun rows hold no forge token, so their live reads are refused; a supplemental authenticated run met both rows' Expect but earns no credit. Blocker: environment, #4173. Status stays implemented.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:121 — 100 is the GitHub REST maximum per_page for the pulls list, so it uses the fewest list calls; completeness is decided by a short page, not by the page size, so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107 — a non-termination bound (100,000 pulls at 100 a page), not a size limit; reaching it returns lookedAt=false (statusgen/ghfetch.go:140), so any value fails closed.
RISK-VALUE: DERIVED — status != http.StatusOK @ statusgen/ghfetch.go:128 (paired at :197; status != 200 @ statusgen/reconcilefold.go:331) — 200 is the HTTP success constant; any other status returns lookedAt=false with the status text, the brief's three-state ground rule.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:312 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:350), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — identical to the blocked row of the derivation table in docs/streams/derived-board/spec.md §2.

### Non-implementer verifier re-run — row 10 fails its pinned literal (spec grew to 41 mutations); rows 4 and 9 exit 1 without a forge read credential — 2026-11-06, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main e9410e9e13540d3f9565de9d986334ea4b644bce

Independent verifier, not the implementer, on merged main at e9410e9e13540d3f9565de9d986334ea4b644bce. The home is a detached worktree at that source, admitted by `deskdispatch --check-verifier` before any row (attestation below). The fixture row 5 writes (statusgen/testdata/tmp-v2.md) was removed after the run, so the home holds only this Evidence edit.

Environment. Every row ran on the host (darwin/arm64, go1.27.2; no row is check:ci, so no container bracket applies) in one `statusgen verifyrun --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --timeout 30m` invocation (installed statusgen v1.0.75), 16:02:32Z to 16:18:21Z, under the normal HOME, with GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null, and no forge credential in the invoking environment. The base is the parent of 8471d921ab93 (#2472), the merge that wired the fold's four inputs. No Command was changed. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#5583 run=9b622c21270788abd434519b3a49ce96e2a4f6c95022a07a825fc50f3695fe10 source=e9410e9e13540d3f9565de9d986334ea4b644bce brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. `statusgen verifyrun --check` on this brief: 7 pass, 3 fail, 0 could-not-run/missing (of 10 Verify rows). Rows 1, 2, 3, 5, 6, 7 and 8 pass. Row 10 failed its Expect. Rows 4 and 9 exited 1 for an environmental reason (below), so they count as failed witnesses but not as observed failures of the delivered behaviour.

Output digests compared with the sha256 of the expected text: row 1 `suites-at-floor=3`, row 2 `ok`, row 6 the count 16 (floor 3), row 7 the count 15 (floor 1). Rows 3 and 5 carry extra stderr, so their digests were not decoded. A supplemental offline run of row 5's lint at this source (no row credit) exited 0 and printed the eligibility NOTICE for demo/01 on rec:ingest/06 that the Expect names.

Row 10, the failed obligation. Its output digest sha256:f5951214ba30 is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, so every one of the 41 mutations and the positive control were caught, but the row pins exactly 36 and fails as written. statusgen/reconcilefold-mutations.json holds 36 mutations at e23fcd4ba^1 and 41 at e23fcd4ba, the merge of medici-finance/assay#5477; the five added in c715add3f are the `tracking:` cross-repository attestation mutations. That PR did not re-baseline this literal, which the row's Expect requires of any change that adds a mutation. `deskrebaseline docs/streams/derived-board/brief-03-reconcile-derivation.md --row 10` (dry run) printed `verdict: refused:behaviour-changed` with the plan "file the issue". The guards are intact; the defect is the stale pinned count.

Rows 4 and 9. Both rows state that they need a read credential in env. An admitted verifyrun row strips GH_TOKEN, GITHUB_TOKEN and their enterprise twins (statusgen/verifieradmission.go:191-195), and the run supplied none, so both live reconciles ran without a credential. Their output was not captured beyond the digests, so this cause is read from source and from the earlier runs above, not observed in this run's output. Row 9's fail-first base run at 51e4a86cb49c was red (rc=1) and its head run failed; with no credential on either side, that pair does not show whether the row discriminates. No other row is risk-selected for fail-first (`base=- not-selected`). The blocker for these two rows is the same as in the 2026-10-29 and 2026-10-30 runs (#4173).

Reviewer question (1). No input found prints a negative without lookedAt=true: a pull list still returning full pages at the cap returns lookedAt=false (statusgen/ghfetch.go:140), and the open-issues cap returns lookedAt=false (statusgen/reconcilefold.go:366). Reviewer question (2). deriveOne (statusgen/lifecycle.go:188) applies the spec §2 precedence; the blocked label set at statusgen/lifecycle.go:160 equals the label half of the spec's blocked row, and `blocked-by: env` is handled by the caller (statusgen/lifecycle.go:159).

Risk-bearing value. Trigger: none fires (risk is present, every field is no, no risk-classed path). Enumeration recorded anyway over statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go at this source: githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49; http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:56; fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107; perPage = 100 @ statusgen/ghfetch.go:121; status != http.StatusOK @ statusgen/ghfetch.go:128 and :197; reviews per_page=100 @ statusgen/ghfetch.go:192; blockingIssueLabels @ statusgen/lifecycle.go:160; uuidV4Re @ statusgen/briefv2.go:84; default Version = 1 @ statusgen/briefv2.go:223 and statusgen/reconcilefold.go:91; Version < 1 refused @ statusgen/briefv2.go:438; openIssuePages = 20 @ statusgen/reconcilefold.go:328; perPage = 100 @ statusgen/reconcilefold.go:339; status != 200 @ statusgen/reconcilefold.go:347; reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81. None is irreversible: the tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:121 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:136), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:140), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:328 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:366), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=7 rows_total=10 (rows 1, 2, 3, 5, 6, 7, 8 pass; row 10 fails its pinned literal; rows 4 and 9 exit 1 without a forge read credential)

**VERIFY: FAIL** — row 10: the mutation harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.` against the pinned `Totals: 36 caught, …`; medici-finance/assay#5477 grew reconcilefold-mutations.json from 36 to 41 without re-baselining the row (deskrebaseline: refused:behaviour-changed). Every guard is caught. Rows 4 and 9 also exit 1 because admitted rows carry no forge read credential (#4173). Status stays implemented.
### Non-implementer verifier re-run — row 10 still fails its pinned literal (41 mutations caught, row pins 36); rows 4 and 9 exit 1 in the admitted row environment — 2026-11-11, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 9f2543377f9e6d13c4b466134d5785313e02e1b8

Independent verifier, not the implementer, on merged main at 9f2543377f9e6d13c4b466134d5785313e02e1b8, admitted under desk-tools v1.0.82. The home is a detached worktree at that source, admitted by `deskdispatch --check-verifier` before any row (attestation below). The fixture row 5 writes (statusgen/testdata/tmp-v2.md) was removed after the run, so the home holds only this Evidence edit.

Environment. Every row ran on the host (darwin/arm64, go1.27.3; no row is check:ci, so no container bracket applies) in one `statusgen verifyrun --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --timeout 30m --dry-run` invocation (installed statusgen v1.0.82, through the cell launcher), 19:24:58Z to 19:42:26Z, with GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, the shared Go module and build caches, and no forge credential in the row environment. The base is the parent of 8471d921ab93 (#2472), the merge that wired the fold's four inputs. No Command was changed. Rows ran with the cell's own config home, because the launcher pins it and statusgen reads the roster only from it. The statusgen module does not write the desk audit log, and none of the audit lines added during the run came from a test. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#6172 run=d2a3248392247e51910e892823045514a6b814eea6301595f00c2cc92533982b source=9f2543377f9e6d13c4b466134d5785313e02e1b8 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 3, 5, 6, 7 and 8 pass. Row 10 fails its Expect. Rows 4 and 9 exit 1. 7 of 10 pass.

Output digests were compared with the sha256 of the expected text plus a trailing newline. These match: row 1 is `suites-at-floor=3`, row 2 is `ok`, row 6 is the count 16 (floor 3) and row 7 is the count 15 (floor 1). Rows 3 and 5 carry extra stderr, so their digests were not decoded and those rows are scored on exit status alone.

Row 10 is the failed obligation. Its digest sha256:f5951214ba30 is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, the same as on 2026-11-06. Every one of the 41 mutations and the positive control were caught. The row pins exactly 36, so it fails as written. statusgen/reconcilefold-mutations.json holds 41 mutations at this source; its last changes are fc671b2c0, c715add3f and 5c6c92320, and none of them re-baselined the literal. The guards are intact; the defect is the stale pinned count, still open as medici-finance/assay#2852.

Rows 4 and 9. Both rows state that they need a read credential in env. An admitted verifyrun row strips GH_TOKEN, GITHUB_TOKEN and their enterprise twins (statusgen/verifieradmission.go:195), and this run supplied none. Only the digests of their output were kept, so this run did not observe the cause; it rests on source and on the runs of 2026-10-29, 2026-10-30 and 2026-11-06 above. Row 9's fail-first base run at 51e4a86cb49c was red (rc=1) and its head run failed. Neither side held a credential, so the pair does not show whether the row discriminates. No other row is risk-selected for fail-first (`base=-`). The blocker for these two rows is unchanged: medici-finance/assay#4173. No supplemental diagnosis is recorded. A diagnostic re-run under the cell config home was refused by the session's permission classifier and not retried, and one under a throwaway config home was refused for having no roster.

Risk-bearing value. Trigger: none fires (risk is present, every field is no, no risk-classed path). The enumeration over statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go at this source, every line re-read here: githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49; http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:56; fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107; perPage = 100 @ statusgen/ghfetch.go:121; status != http.StatusOK @ statusgen/ghfetch.go:128 and :197; reviews per_page=100 @ statusgen/ghfetch.go:192; blockingIssueLabels @ statusgen/lifecycle.go:160; uuidV4Re @ statusgen/briefv2.go:84; default Version = 1 @ statusgen/briefv2.go:223 and statusgen/reconcilefold.go:91; Version < 1 refused @ statusgen/briefv2.go:438; openIssuePages = 20 @ statusgen/reconcilefold.go:328; perPage = 100 @ statusgen/reconcilefold.go:339; status != 200 @ statusgen/reconcilefold.go:347; reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81. None is irreversible. The tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:121 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:136), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:140), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:328 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:366), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=7 rows_total=10 (rows 1, 2, 3, 5, 6, 7 and 8 pass; row 10 fails its pinned literal; rows 4 and 9 exit 1 without a forge read credential)

**VERIFY: FAIL** — row 10: the mutation harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.` against the pinned `Totals: 36 caught, …`. The literal is still stale (medici-finance/assay#2852), and every guard is caught. Rows 4 and 9 also exit 1 because admitted rows carry no forge read credential (medici-finance/assay#4173). Status stays implemented.
### Non-implementer verifier re-run — row 10 still fails its pinned literal (41 mutations caught, row pins 36); rows 4 and 9 exit 1 in the admitted row environment — 2026-11-12, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main c77685c72dd8664fdb275de1050248d412626898

Independent verifier, not the implementer, on merged main at c77685c72dd8664fdb275de1050248d412626898, admitted under desk-tools v1.0.83. The home is a detached worktree at that source, admitted by `deskdispatch --check-verifier` before any row (attestation below). The fixture row 5 writes (statusgen/testdata/tmp-v2.md) was removed after the run, so the home holds only this Evidence edit. Since the 2026-11-11 source 9f2543377f9e, none of statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go or reconcilefold.go has changed, and reconcilefold-mutations.json still holds 41 mutations.

Environment. Every row ran on the host (darwin/arm64, go1.27.4; no row is check:ci, so no container bracket applies) in one `statusgen verifyrun --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --timeout 30m --dry-run` invocation (installed statusgen v1.0.83, through the cell launcher), 23:02:53Z to 23:19:53Z, with GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, the shared Go module and build caches, and no forge credential in the row environment. The base is the parent of 8471d921ab93 (#2472), the merge that wired the fold's four inputs. No Command was changed. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#6321 run=3f7f378ca62e2d8da946ba104293fe3cd44ff2497f6717551d83b4e7de71825b source=c77685c72dd8664fdb275de1050248d412626898 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 3, 5, 6, 7 and 8 pass. Row 10 fails its Expect. Rows 4 and 9 exit 1. 7 of 10 pass.

Output digests were compared with the sha256 of the expected text plus a trailing newline. These match: row 1 is `suites-at-floor=3`, row 2 is `ok`, row 6 is the count 16 (floor 3) and row 7 is the count 15 (floor 1). Rows 3 and 5 carry extra stderr, so their digests were not decoded and those rows are scored on exit status alone.

Row 10 is the failed obligation. Its digest sha256:f5951214ba30 is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, the same as on 2026-11-06 and 2026-11-11. Every one of the 41 mutations and the positive control were caught. The row pins exactly 36, so it fails as written. The guards are intact; the defect is the stale pinned count, still open as medici-finance/assay#2852.

Rows 4 and 9. Both rows state that they need a read credential in env. An admitted verifyrun row strips GH_TOKEN, GITHUB_TOKEN and their enterprise twins, and this run supplied none. A supplemental no-credit diagnosis after the run (23:20:17Z to 23:24:36Z) ran the rows' shared `go run . reconcile --root . --repo medici-finance/assay --json` read with those variables unset, and exited 0. derived-board/02 derived `unknown` with reason HTTP 429 on the PR #80 read, which fails row 4's assertion, and the open-issues read was refused HTTP 403 and per-PR reads were could-not-check, so `unread` was non-empty, which fails row 9's assertion. Both are the missing credential, not the delivered code. Row 9's fail-first base run at 51e4a86cb49c was red (rc=1) and its head run failed; neither side held a credential, so the pair does not show whether the row discriminates. No other row is risk-selected for fail-first (`base=-`). The blocker for these two rows is unchanged: medici-finance/assay#4173.

Risk-bearing value. Trigger: none fires (risk is present, every field is no, no risk-classed path). The enumeration over statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go at this source, every line re-read here: githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49; http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:56; fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107; perPage = 100 @ statusgen/ghfetch.go:121; status != http.StatusOK @ statusgen/ghfetch.go:128 and :197; reviews per_page=100 @ statusgen/ghfetch.go:192; blockingIssueLabels @ statusgen/lifecycle.go:160; uuidV4Re @ statusgen/briefv2.go:84; Version < 1 refused @ statusgen/briefv2.go:438; openIssuePages = 20 @ statusgen/reconcilefold.go:328; perPage = 100 @ statusgen/reconcilefold.go:339; status != 200 @ statusgen/reconcilefold.go:347; reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81. None is irreversible. The tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:121 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:136), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:140), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:328 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:366), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=7 rows_total=10 (rows 1, 2, 3, 5, 6, 7 and 8 pass; row 10 fails its pinned literal; rows 4 and 9 exit 1 without a forge read credential)

**VERIFY: FAIL** — row 10: the mutation harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.` against the pinned `Totals: 36 caught, …`. The literal is still stale (medici-finance/assay#2852), and every guard is caught. Rows 4 and 9 also exit 1 because admitted rows carry no forge read credential (medici-finance/assay#4173). Status stays implemented.
### Non-implementer verifier re-run — row 10 still fails its pinned literal (41 mutations caught, row pins 36); rows 4 and 9 exit 1 in the admitted row environment — 2026-11-16, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main b7c7b20e214d4cf5fa423ab0a590741ddccffe35

Independent verifier, not the implementer, on merged main at b7c7b20e214d4cf5fa423ab0a590741ddccffe35, admitted under desk-tools v1.0.85. The home is a detached worktree at that source. `deskdispatch --check-verifier` admitted it before any row and again after the run (attestation below). Row 5 writes a fixture (statusgen/testdata/tmp-v2.md). It was removed after the run, so the home holds only this Evidence edit. Since the 2026-11-12 source c77685c72dd8, statusgen/reconcilefold.go changed in foldVerified: latestCoveragePass replaces flipLatestPass, and the witness Run and diagnostic now name a canonical v2 record run. None of ghfetch.go, reconcile.go, lifecycle.go or briefv2.go changed. reconcilefold-mutations.json still holds 41 mutations.

Environment. Every row ran on the host (darwin/arm64, go1.27.4). No row is check:ci, so no container bracket applies. All rows ran in one `statusgen verifyrun --brief docs/streams/derived-board/brief-03-reconcile-derivation.md --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --timeout 30m --dry-run` invocation (installed statusgen v1.0.85, through the cell launcher), from 16:45:19Z to 17:19:10Z. The environment set GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null, used the shared Go module and build caches, and held no forge credential for the rows. The base is the parent of 8471d921ab93 (#2472), the merge that wired the fold's four inputs. No Command was changed. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#6627 run=bcdee17c737b189b9ff48402af122ce2c05fba157040bae9e794a73259c8eb1d source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 3, 5, 6, 7 and 8 pass. Row 10 fails its Expect. Rows 4 and 9 exit 1. 7 of 10 pass.

To check the output digests, each was compared with the sha256 of the expected text plus a trailing newline. These match: row 1 is `suites-at-floor=3`, row 2 is `ok`, row 6 is the count 16 (floor 3) and row 7 is the count 15 (floor 1). Rows 3 and 5 also write to stderr, so their digests were not decoded. Those two rows are scored on exit status alone.

Row 10 is the failed obligation. Its digest sha256:f5951214ba30 is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, the same as on 2026-11-06, 2026-11-11 and 2026-11-12. The digest of the pinned text `Totals: 36 caught, 0 NOT CAUGHT, 0 could-not-mutate.` would be sha256:076108ff58b9. The harness caught all 41 mutations and the positive control, so the guards are intact. The row pins exactly 36, so it fails as written. The defect is the stale pinned count, previously recorded against medici-finance/assay#2852. This run did not re-check that issue's state.

Rows 4 and 9. Both rows need a read credential in env. An admitted verifyrun row strips GH_TOKEN, GITHUB_TOKEN and their enterprise twins, and this run supplied none. Row 9's digest sha256:c6d8d5194265 is not the digest of `fold-test-failed` (sha256:ffe0ce4610fd), so its failure came from the live reconcile half. A supplemental no-credit run of row 9's local half (`go test . -run '^TestFoldWiresAllInputs$' -count=1 -v` in statusgen, 17:19:33Z to 17:19:39Z) exited 0 with `--- PASS: TestFoldWiresAllInputs`. Row 4's digest sha256:bd7b94374bdc matches none of `implemented`, `verified` or `done`. Only digests were kept, so this run did not observe the live read's reason directly. The 2026-11-12 supplemental diagnosis at the same lane observed HTTP 429 on the PR #80 read and HTTP 403 on the open-issues read without a credential. For row 9, the fail-first base run at 51e4a86cb49c was red (rc=1) and the head run failed. Neither side held a credential, so the pair does not show whether the row discriminates. No other row is risk-selected for fail-first (`base=-`). The blocker for these two rows is unchanged: medici-finance/assay#4173.

Risk-bearing value. No trigger fires: risk is present, every field is no, and no risk-classed path is touched. The enumeration covered statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go at this source, with every line re-read here. It found:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:56
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107
- perPage = 100 @ statusgen/ghfetch.go:121
- status != http.StatusOK @ statusgen/ghfetch.go:128 and :197
- reviews per_page=100 @ statusgen/ghfetch.go:192
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:84
- Version < 1 refused @ statusgen/briefv2.go:438
- openIssuePages = 20 @ statusgen/reconcilefold.go:337
- perPage = 100 @ statusgen/reconcilefold.go:348
- status != 200 @ statusgen/reconcilefold.go:356
- reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81

None is irreversible. The tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of these values.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:121 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:137), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:107 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:140), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:337 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:375), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=7 rows_total=10 (rows 1, 2, 3, 5, 6, 7 and 8 pass; row 10 fails its pinned literal; rows 4 and 9 exit 1 without a forge read credential)

**VERIFY: FAIL** — row 10: the mutation harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.` against the pinned `Totals: 36 caught, …`. The literal is still stale (medici-finance/assay#2852), and every guard is caught. Rows 4 and 9 also exit 1 because admitted rows carry no forge read credential (medici-finance/assay#4173). Status stays implemented.

### Non-implementer verifier re-run — blocked: row 10's pinned literal is stale (41 mutations caught, row pins 36); rows 4 and 9 cannot run in the admitted row environment — 2026-11-18, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 283b024f33318f1d811b8e0f42df6f7f63608fa8

Independent verifier, not the implementer, on merged main at 283b024f33318f1d811b8e0f42df6f7f63608fa8, admitted under desk-tools v1.0.87. The home is a detached worktree at that source. `deskdispatch --check-verifier` admitted it before any row (attestation below). Row 5 writes a fixture (statusgen/testdata/tmp-v2.md). It was removed after the run, so the home holds only this Evidence edit. Since the 2026-11-16 source b7c7b20e214d, statusgen/ghfetch.go changed in newGHClient only (#6749): inside an admitted verifyrun or an admitted Verify row, the REST client ignores the token it is given and carries only the run's read-only verifier credential, which a row receives only when its command passes `--acceptance-forge`. None of reconcile.go, lifecycle.go, briefv2.go or reconcilefold.go changed, and reconcilefold-mutations.json still holds 41 mutations.

Environment. Every row ran on the host (darwin/arm64, go1.27.4). No row is check:ci, so no container bracket applies. All rows ran in one `statusgen verifyrun --brief docs/streams/derived-board/brief-03-reconcile-derivation.md --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --delivering-commit 8471d921ab936fefe86b69523a413bc8b2bbe17d --timeout 30m --dry-run` invocation (installed statusgen v1.0.87, through the cell launcher), from 15:09:05Z to 15:26:14Z. The delivering commit is the merge commit of medici-finance/assay#2472, read from the forge; the base is its first parent. The environment set GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null and held no forge credential for the rows. GIT_CONFIG_COUNT was left unset rather than set to 0: v1.0.87 refused `--delivering-commit` with GIT_CONFIG_COUNT set ("selects a native Git profile the library does not qualify; unset it"), and an unset count carries the same zero entries. No Command was changed. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#6906 run=66322eb6b7f6535f1192abfef26f4b5a20f29dd43bbed920191c5744d0b194e5 source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 3, 5, 6, 7 and 8 pass. Row 10 exits 1 against a stale pinned literal (check-definition). Rows 4 and 9 exit 1 with no forge read credential (could-not-run, environment). 7 of 10 pass; no row fails on delivered behaviour.

To check the output digests, each was compared with the sha256 of the expected text plus a trailing newline. These match: row 1 is `suites-at-floor=3`, row 2 is `ok`, row 6 is the count 16 (floor 3) and row 7 is the count 15 (floor 1). Rows 3 and 5 also write to stderr, so their digests were not decoded and they are scored on exit status. Two supplemental host observations, with no acceptance credit, read what those rows print. Row 5's lint half (`go run . --lint --root testdata/v2-smoke` in statusgen, 15:27Z) exited 0 and printed `NOTICE: [eligibility-could-not-check] demo/01: held by rec:ingest/06 — could-not-check (alias rec is unpublished …)`. Row 3's reconcile half with GITHUB_TOKEN=invalid (15:27Z to 15:35Z) gave lookedAt false and reason `HTTP 401: Bad credentials`.


Row 10 is a check-definition blocker, not a failed obligation. Its digest sha256:f5951214ba30 is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, the same as on every run since 2026-11-06. The digest of the pinned text `Totals: 36 caught, 0 NOT CAUGHT, 0 could-not-mutate.` would be sha256:076108ff58b9. The harness caught all 41 mutations and the positive control, so the guards are intact. The row pins exactly 36, so it exits 1 as written. The defect is the row's stale pinned count, not the delivered code, tracked on medici-finance/assay#2852 (open on 2026-11-18).

Rows 4 and 9. Both rows need a forge read credential. Since #6749 an admitted Verify row's REST reads use only the run's read-only verifier credential, and verifyrun hands that credential only to a row whose command passes `--acceptance-forge`. Neither row does, so both read nothing. Row 9's digest sha256:82b9d7916977 is not the digest of `fold-test-failed` (sha256:ffe0ce4610fd), so its failure came from the live reconcile half; supplemental probe S9a shows the local fixture half passing. Row 4's digest sha256:a52477241770 matches none of `implemented` (sha256:59d5b5dd37b8), `verified` (sha256:672eb8316fec) or `done` (sha256:d117fa006ba9). For row 9, the fail-first base run at 51e4a86cb49c was red (rc=1) and the head run failed. Neither side held a credential, so the pair does not show whether the row discriminates. No other row is risk-selected for fail-first (`base=-`). The blocker for these two rows is unchanged: medici-finance/assay#4173 (open), now joined by medici-finance/assay#6746 (open), since the new credential path does not reach rows without `--acceptance-forge`. Supplemental probe S49 ran the reconcile half outside verifyrun with the verifier's read-only credential in GITHUB_TOKEN. It shows row 4's assertion would hold given a credential. Row 9's would not: the open-issues read returned HTTP 401 under that credential, and four per-PR CLI reads failed, so `unread` is non-empty and no brief derives blocked. A second, bounded copy of that probe was stopped before it finished and is not reported.

Risk-bearing value. No trigger fires: risk is present, every field is no, and no risk-classed path is touched. The enumeration covered statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go at this source, re-read here. It found:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:68
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:119
- perPage = 100 @ statusgen/ghfetch.go:133
- status != http.StatusOK @ statusgen/ghfetch.go:140 and :209
- reviews per_page=100 @ statusgen/ghfetch.go:204
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:84
- Version < 1 refused @ statusgen/briefv2.go:438
- openIssuePages = 20 @ statusgen/reconcilefold.go:337
- perPage = 100 @ statusgen/reconcilefold.go:348
- status != 200 @ statusgen/reconcilefold.go:356
- reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81

The newGHClient change added no literal. None of these values is irreversible. The tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:133 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:148), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:119 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:152), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:337 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:375), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=7 rows_total=10 (rows 1, 2, 3, 5, 6, 7 and 8 pass; row 10 is check-definition: a stale pinned literal; rows 4 and 9 are could-not-run: no forge read credential in the admitted row)

**VERIFY: BLOCKED** — 7/10 rows pass, and no row fails on delivered behaviour. Row 10 is check-definition: the harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, so every guard and the positive control are caught, but the row pins `Totals: 36 caught, …`, a stale literal (medici-finance/assay#2852). Rows 4 and 9 are could-not-run (environment): admitted rows carry no forge read credential (medici-finance/assay#4173, medici-finance/assay#6746), and in the supplemental probe the read-only verifier credential also got HTTP 401 on the open-issues read that row 9 needs. Status stays implemented.
### Correction note: 2026-11-18, verifier App (claude-opus-5-5 verifier, strong tier), merged main c5df2f7f09bb355c9fcd4aad94994a781112c191

This note corrects the outcome record of the 2026-11-18 re-run above (attestation medici-finance/assay#6906, merged main 283b024f33318f1d811b8e0f42df6f7f63608fa8). No Verify row was re-run for this note. That pass's rows, per-row results, attempts and blocker stand unchanged.

- That pass's outcome record, 03-20261118T160247Z-2fe1aa9fb5c2.json under the derived-board verify outcomes, listed only #2472 as a merged change that delivered this brief. It left out #199, the original delivery (merge a5cbb2212b3db9ff765af640c0b1badb5f6b23c2). This brief's Evidence and the derived-board/03 records from 2026-10-29 to 2026-11-16 list both.
- This note re-issues that pass's blocked outcome as a new record that lists #199 and #2472. The 160247Z record is superseded and is removed from this branch; it was never on main.

Verification-Attestation: medici-finance/assay#7057 run=9694a4da21b1a68ba3e4e5910b47ae2779e792708c2a0bae9107e5bac0d2d3c9 source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — unchanged from the 2026-11-18 re-run above: 7/10 rows pass and no row fails on delivered behaviour. Row 10 is check-definition (medici-finance/assay#2852); rows 4 and 9 are could-not-run (medici-finance/assay#4173, medici-finance/assay#6746). Status stays implemented.
### Non-implementer verifier re-run under medici-finance/assay#7057 at merged main c5df2f7f09bb355c9fcd4aad94994a781112c191 — blocked: row 10's pinned literal is stale (41 mutations caught, row pins 36); rows 4 and 9 cannot run in the admitted row environment — 2026-11-18, assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier)

This is a fresh run of the full Verify table under attestation medici-finance/assay#7057. It supersedes the 2026-11-18 observation under medici-finance/assay#6906 at 283b024f33318f1d811b8e0f42df6f7f63608fa8. It also supersedes the correction note above where that note says the #6906 outcome is re-issued: the outcome record for this brief is now built from this run, not from the #6906 pass.

Independent verifier, not the implementer, on merged main at c5df2f7f09bb355c9fcd4aad94994a781112c191, admitted under desk-tools v1.0.87. The home is a detached worktree at that source. `deskdispatch --check-verifier` admitted it before any row (attestation below). Row 5 writes a fixture (statusgen/testdata/tmp-v2.md). It was removed after the run, so the home holds only this Evidence edit. Since 283b024f3331, none of statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go, reconcilefold.go, reconcilefold-mutations.json, statusgen/README.md or tools/desk/cmd/muhar changed. reconcilefold-mutations.json still holds 41 mutations. statusgen/verifyrun.go changed only to give container-lane rows a roster copy (#6904); the host row credential path is unchanged.

Environment. Every row ran on the host (darwin/arm64, go1.27.4). No row is check:ci, so no container bracket applies. All rows ran in one `statusgen verifyrun --brief docs/streams/derived-board/brief-03-reconcile-derivation.md --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --delivering-commit 8471d921ab936fefe86b69523a413bc8b2bbe17d --timeout 30m --dry-run` invocation (installed statusgen v1.0.87, through the cell launcher), from 21:28:49Z to 21:42:50Z, exit 1. The delivering commit is the merge commit of medici-finance/assay#2472; the base is its first parent. The environment set GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null and held no forge credential for the rows. GIT_CONFIG_COUNT was left unset rather than set to 0, because v1.0.87 refuses `--delivering-commit` with it set; an unset count carries the same zero entries. No Command was changed. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#7057 run=9694a4da21b1a68ba3e4e5910b47ae2779e792708c2a0bae9107e5bac0d2d3c9 source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 3, 5, 6, 7 and 8 pass. Row 10 exits 1 against a stale pinned literal (check-definition). Rows 4 and 9 exit 1 with no forge read credential (could-not-run, environment). 7 of 10 pass; no row fails on delivered behaviour.

To check the output digests, each was compared with the sha256 of the expected text plus a trailing newline. These match: row 1 is `suites-at-floor=3`, row 2 is `ok`, row 6 is the count 16 (floor 3) and row 7 is the count 15 (floor 1). Row 8's digest is that of empty output. Rows 3 and 5 also write to stderr, so their digests were not decoded and they are scored on exit status. Two supplemental host observations, with no acceptance credit, were taken after the run.


Row 10 is a check-definition blocker, not a failed obligation. Its digest sha256:f5951214ba30 is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. The pinned text `Totals: 36 caught, 0 NOT CAUGHT, 0 could-not-mutate.` would give sha256:076108ff58b9. The harness caught all 41 mutations and the positive control, so the guards are intact. The row pins exactly 36, so it exits 1 as written. The defect is the row's stale pinned count, not the delivered code, tracked on medici-finance/assay#2852 (open on 2026-11-18).

Rows 4 and 9. Both rows need a forge read credential. An admitted Verify row's REST reads use only the run's read-only verifier credential, and verifyrun hands that credential only to a row whose command passes `--acceptance-forge`. Neither row does, so both read nothing. Row 9's digest sha256:8464eceed184 is not the digest of `fold-test-failed` (sha256:ffe0ce4610fd), so its failure came from the live reconcile half; supplemental probe S9a shows the local fixture half passing. Row 4's digest sha256:bb2ab5e351d5 matches none of `implemented` (sha256:59d5b5dd37b8), `verified` (sha256:672eb8316fec) or `done` (sha256:d117fa006ba9). For row 9, the fail-first base run at 51e4a86cb49c was red (rc=1) and the head run failed. Neither side held a credential, so the pair does not show whether the row discriminates. No other row is risk-selected for fail-first (`base=-`). The blocker for these two rows is unchanged: medici-finance/assay#4173 and medici-finance/assay#6746, both open on 2026-11-18.

Risk-bearing value. No trigger fires: risk is present, every field is no, and no risk-classed path is touched. The enumeration covered statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go at this source, re-read here. It found:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:49
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:68
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:119
- perPage = 100 @ statusgen/ghfetch.go:133
- status != http.StatusOK @ statusgen/ghfetch.go:140 and :209
- reviews per_page=100 @ statusgen/ghfetch.go:204
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:84
- Version < 1 refused @ statusgen/briefv2.go:438
- openIssuePages = 20 @ statusgen/reconcilefold.go:337
- perPage = 100 @ statusgen/reconcilefold.go:348
- status != 200 @ statusgen/reconcilefold.go:356
- reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81

None of these values is irreversible. The tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:133 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:148), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:119 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:152), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:337 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:375), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=7 rows_total=10 (rows 1, 2, 3, 5, 6, 7 and 8 pass; row 10 is check-definition: a stale pinned literal; rows 4 and 9 are could-not-run: no forge read credential in the admitted row)

**VERIFY: BLOCKED** — 7/10 rows pass, and no row fails on delivered behaviour. Row 10 is check-definition: the harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, so every guard and the positive control are caught, but the row pins `Totals: 36 caught, …`, a stale literal (medici-finance/assay#2852). Rows 4 and 9 are could-not-run (environment): admitted rows carry no forge read credential (medici-finance/assay#4173, medici-finance/assay#6746). Status stays implemented.
### Non-implementer verifier re-run under medici-finance/assay#7562 at merged main 034614a8c462b094fa7ec9396c4d70f6e6595a80 — blocked: row 10's pinned literal is stale (41 mutations caught, row pins 36); rows 4 and 9 cannot run in the admitted row environment — 2026-11-24, assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier)

Independent verifier, not the implementer, on merged main at 034614a8c462b094fa7ec9396c4d70f6e6595a80, admitted under desk-tools v1.0.92. The home is a detached worktree at that source. `deskdispatch --check-verifier` admitted it before any row (rc=0; attestation below). Row 5 writes a fixture (statusgen/testdata/tmp-v2.md). It was removed after the run, so the home holds only this Evidence edit. Since c5df2f7f09bb, statusgen/ghfetch.go, reconcile.go and reconcilefold.go changed only to add a GitLab read branch (#7252): when the roster binds the repository to GitLab, merge requests and open-issue labels are read through deskread; the GitHub REST path is unchanged. lifecycle.go and briefv2.go did not change. statusgen/README.md gained documentation lines; tools/desk/cmd/muhar changed only in tests. reconcilefold-mutations.json still holds 41 mutations.

Environment. Every row ran on the host (darwin/arm64, go1.27.4). No row is check:ci, so no container bracket applies. All rows ran in one `statusgen verifyrun --brief docs/streams/derived-board/brief-03-reconcile-derivation.md --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --delivering-commit 8471d921ab936fefe86b69523a413bc8b2bbe17d --timeout 30m --dry-run` invocation (installed statusgen v1.0.92, through the cell launcher), from 16:46:06Z to 17:06:28Z, exit 1. The delivering commit is the merge commit of medici-finance/assay#2472; the base is its first parent. The environment removed every GIT_* variable and SSH_ASKPASS, then set GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0, GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null, and held no forge credential for the rows. v1.0.92 accepted `--delivering-commit` with GIT_CONFIG_COUNT=0 set. No Command was changed. gate: model. Risk metadata is present and every field is no (irreversible: no).

Verification-Attestation: medici-finance/assay#7562 run=a5d7276ec5752b8d063fe9dd6516736c399471c26d8ae16f9083f90e8b4289de source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Row accounting. Rows 1, 2, 5, 6, 7 and 8 pass. Row 10 exits 1 against a stale pinned literal (check-definition). Rows 4 and 9 exit 1 with no forge read credential (could-not-run, environment). Row 3 exits 0 but is credited could-not-run for the same cause (medici-finance/assay#4173): its command does not pass `--acceptance-forge`, so verifyrun hands it no run credential, the client sends no request, and the refusal comes back as `HTTP transport error: could-not-check: …`, which satisfies `reason.startswith('HTTP')`. The 401 path the row exists to check was never exercised. Re-run on the host after the review with the admitted-row git pins and no run credential, row 3's command printed `lookedAt= False`, `reason= HTTP transport error: could-not-check: inside an admitted Verify row the forge is read only with the verifier's run-scoped read-only credential, and the run handed this row none` and `ok`, exit 0, with no request made. The amendment that clears row 3 asserts `reason.startswith('HTTP 401')`, tracked on medici-finance/assay#4173. 6 of 10 pass; no row fails on delivered behaviour.

To check the output digests, each was compared with the sha256 of the expected text plus a trailing newline. These match: row 1 is `suites-at-floor=3`, row 2 is `ok`, row 6 is the count 16 (floor 3) and row 7 is the count 15 (floor 1). Row 8's digest is that of empty output. Rows 3 and 5 also write to stderr, so their digests were not decoded and they are scored on exit status. Two supplemental host observations, with no acceptance credit, were taken after the run.


Row 10 is a check-definition blocker, not a failed obligation. Its digest sha256:f5951214ba30 is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. The pinned text `Totals: 36 caught, 0 NOT CAUGHT, 0 could-not-mutate.` would give sha256:076108ff58b9. The harness caught all 41 mutations and the positive control, so the guards are intact. The row pins exactly 36, so it exits 1 as written. The defect is the row's stale pinned count, not the delivered code, tracked on medici-finance/assay#2852 (open on 2026-11-24).

Row 10 clears once medici-finance/assay#7008 lands: that open draft amends the row to assert `0 NOT CAUGHT` and a floor of 41 caught, so the next verifier re-runs row 10 after that merge.

Rows 4 and 9. Both rows need a forge read credential. An admitted Verify row's REST reads use only the run's read-only verifier credential, and verifyrun hands that credential only to a row whose command passes `--acceptance-forge`. Neither row does, so both read nothing. Row 9's digest sha256:94bcc0ff9a15 is not the digest of `fold-test-failed` (sha256:ffe0ce4610fd), so its failure came from the live reconcile half; supplemental probe S9a shows the local fixture half passing. Row 4's digest sha256:81ca5e6574e6 matches none of `implemented` (sha256:59d5b5dd37b8), `verified` (sha256:672eb8316fec) or `done` (sha256:d117fa006ba9). For row 9, the fail-first base run at 51e4a86cb49c was red (rc=1) and the head run failed. Neither side held a credential, so the pair does not show whether the row discriminates. No other row is risk-selected for fail-first (`base=-`). The blocker for these two rows is unchanged: medici-finance/assay#4173 and medici-finance/assay#6746, both open on 2026-11-24.

Risk-bearing value. No trigger fires: risk is present, every field is no, and no risk-classed path is touched. The enumeration covered statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go at this source, re-read here; the GitLab branch added no literal in these files, and line numbers moved. It found:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:52
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:71
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:122
- perPage = 100 @ statusgen/ghfetch.go:139
- status != http.StatusOK @ statusgen/ghfetch.go:146 and :215
- reviews per_page=100 @ statusgen/ghfetch.go:210
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:84
- Version < 1 refused @ statusgen/briefv2.go:438
- openIssuePages = 20 @ statusgen/reconcilefold.go:337
- perPage = 100 @ statusgen/reconcilefold.go:351
- status != 200 @ statusgen/reconcilefold.go:359
- reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81

None of these values is irreversible. The tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:139 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:154), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:122 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:158), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:337 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:378), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=6 rows_total=10 (rows 1, 2, 5, 6, 7 and 8 pass; row 10 is check-definition: a stale pinned literal; rows 3, 4 and 9 are could-not-run: no forge read credential in the admitted row)

**VERIFY: BLOCKED** — 6/10 rows pass, and no row fails on delivered behaviour. Row 10 is check-definition: the harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, so every guard and the positive control are caught, but the row pins `Totals: 36 caught, …`, a stale literal (medici-finance/assay#2852). Rows 3, 4 and 9 are could-not-run (environment): admitted rows carry no forge read credential (medici-finance/assay#4173, medici-finance/assay#6746), and row 3's exit 0 came from the refused request, not from a 401. Status stays implemented.

Verification-Attestation: medici-finance/assay#7941 run=d0257c6f9f05a36166257fa55a9b49845777dc5cd2a0d645c101a461b4867d29 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Independent verifier, not the implementer, on merged main at afc01d2f9a2450a9ae6bbafa67fe36e7640178ff, admitted under desk-tools v1.0.96. The home is a detached worktree at that source. `deskdispatch --check-verifier` admitted it before any row (rc=0; attestation above). This run supersedes the 2026-11-25 run at 77ff0f2222a2 (medici-finance/assay#7704), which executed the version-5 row 3. Main redefined Verify row 3 in medici-finance/assay#7786 (brief version 5 to 6). It is now the local fake-forge test `TestApplyCouldNotCheckExitsNonzero`, which expects HTTP 401, and this run executed that version-6 row 3. Row 5 writes a fixture (statusgen/testdata/tmp-v2.md). It was removed after the run, so the home holds only this Evidence edit. Since 77ff0f2222a2, three declared files changed. statusgen/main.go added the `--coverage-replay-at` flag and `--brief` help text, and left the reconcile verb and the `--lint` arm untouched. statusgen/README.md gained a "Replay coverage" section; row 7's count is still 15. tools/desk/cmd/muhar changed its runner, selection and state code. ghfetch.go, lifecycle.go, briefv2.go, reconcile.go, reconcilefold.go, reconcilefold-mutations.json, brieffile.go and lifecycle_test.go are unchanged.

Environment. Every row ran on the host (darwin/arm64, go1.27.4, git 2.56.1). No row is check:ci, so no container bracket applies and no Admission-Bracket line exists. All rows ran in one `statusgen verifyrun --brief docs/streams/derived-board/brief-03-reconcile-derivation.md --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --delivering-commit 8471d921ab936fefe86b69523a413bc8b2bbe17d --timeout 30m` invocation (installed statusgen v1.0.96, through the cell launcher), from 01:30:27Z to 01:56:01Z. The delivering commit is the merge commit of medici-finance/assay#2472, and the base is its first parent. The run used the declared verifier Git environment: every GIT_* variable and SSH_ASKPASS unset, GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0, KUBECONFIG=/dev/null, and no forge token. The session's wrapper shell was killed at about 01:34Z, so verifyrun's own exit status was not captured. verifyrun kept running and finished every row: its stdout lists all 10 rows, and it wrote this witness table. `statusgen verifyrun --check` on the result exits 1 and prints `6 pass, 4 fail, 0 could-not-run/missing (of 10 Verify rows); 0 author-added with no acceptance credit`.

Credit. `statusgen verifyrun --bracket-digest --witness <copy of this brief outside the home> --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff` exits 2 and prints `… carries no Admission-Bracket: line, so there is nothing to check`. It prints no `credit=` line, so no row of this run is credited. The attempt is recorded as uncredited (credit-unchecked).

Row accounting. Rows 1, 2, 3, 6, 7 and 8 pass. Row 3 is the version-6 test. Its command exits 0 only when both `--- PASS: TestApplyCouldNotCheckExitsNonzero ` and `HTTP 401` appear in the `go test -v` output. The 401 comes from the test's own local stub server (statusgen/reconcileapply_cli_test.go:90), so the row needs no forge credential. Row 10 exits 1 against a stale pinned literal (check-definition). Rows 4 and 9 exit 1 because they have no forge read credential (could-not-run, environment). Row 5 is recorded `fail` by verifyrun: `output does not contain "[eligibility-could-not-check] demo/01: held by rec:ingest/06"`. Its cause is environmental (could-not-run, environment), as explained below.

To check the output digests, each was compared with the sha256 of the expected text plus a trailing newline. These match: row 1 is `suites-at-floor=3` (51393e15c6f7), row 2 is `ok` (dc51b8c96c2d), row 6 is the count 16 (e6c21e8d260f, floor 3) and row 7 is the count 15 (238903180cc1, floor 1). Row 8's digest is that of empty output (e3b0c44298fc). Row 3's output contains test timings, so its digest was not decoded. It is scored on exit status, and its command's two `grep -F` gates enforce both expected strings. Supplemental host observations, with no acceptance credit, were taken after the run.


Row 5. Since medici-finance/assay#7389, verifyrun checks the Expect cell's `output contains` clause. The 2026-11-24 and 2026-11-25 runs scored this row on exit status alone, and its trailing `echo rc=$?` always exits 0. An admitted host row runs with a fresh, empty HOME and no ASSAY_* variables, so `statusgen --lint` finds no roster and refuses its configuration before the eligibility evaluator runs. The NOTICE therefore never prints (probe S5e). With a roster, the same lint exits 0 with LINT: PASS and prints the expected NOTICE (probe S5). The delivered evaluator behaves as specified, and the row cannot reach it under admission. The open issue whose subject is this cause is medici-finance/assay#7103: admitted host rows get an empty HOME, so roster-reading tools refuse.

Row 10 is a check-definition blocker, not a failed obligation. Its digest sha256:f5951214ba30 is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. The pinned text `Totals: 36 caught, 0 NOT CAUGHT, 0 could-not-mutate.` would give sha256:076108ff58b9. The harness caught all 41 mutations and the positive control, so the guards are intact. The row pins exactly 36, so it exits 1 as written. The defect is the row's stale pinned count, not the delivered code. It is tracked on medici-finance/assay#2852 (open on 2026-12-01). Row 10 clears once medici-finance/assay#7008 lands: that open PR amends the row to assert `0 NOT CAUGHT` and a floor of 41 caught.

Rows 4 and 9. Both rows need a forge read credential. An admitted Verify row's REST reads use only the run's read-only verifier credential, and verifyrun hands that credential only to a row whose command passes `--acceptance-forge`. Neither row does, so both read nothing (medici-finance/assay#4173, medici-finance/assay#6746, both open on 2026-12-01). Row 9's fail-first base run is red: at 51e4a86cb49c it prints `fold-test-failed` (sha256:ffe0ce4610fd), because the fold test does not exist there. At head, row 9's digest sha256:62e0c593d6cb is not that of `fold-test-failed`, so the head failure came from the live reconcile half. Probe S9a shows the local fixture half passing. Row 4's digest sha256:d0e248e40177 matches none of `implemented` (59d5b5dd37b8), `verified` (672eb8316fec) or `done` (d117fa006ba9).

Risk-bearing value. No trigger fires: risk is present, every field is no, and no risk-classed path is touched. The enumeration covered statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go at this source, re-read here. It found:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:52
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:71
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:122
- perPage = 100 @ statusgen/ghfetch.go:139
- status != http.StatusOK @ statusgen/ghfetch.go:146 and :215
- reviews per_page=100 @ statusgen/ghfetch.go:210
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:84
- Version < 1 refused @ statusgen/briefv2.go:438
- openIssuePages = 20 @ statusgen/reconcilefold.go:337
- perPage = 100 @ statusgen/reconcilefold.go:351
- status != 200 @ statusgen/reconcilefold.go:359
- reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81

None of these values is irreversible. The tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:139 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:154), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:122 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:158), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:337 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:378), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=6 rows_total=10 (rows 1, 2, 3, 6, 7 and 8 pass; row 10 is check-definition: a stale pinned literal; rows 4 and 9 are could-not-run: no forge read credential in the admitted row; row 5 is could-not-run: no roster in the admitted row's empty HOME)

**VERIFY: BLOCKED** — 6/10 rows pass, and no row fails on delivered behaviour. Row 10 is check-definition: the harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, so every guard and the positive control are caught, but the row pins `Totals: 36 caught, …`, a stale literal (medici-finance/assay#2852). Rows 4 and 9 are could-not-run (environment): admitted rows carry no forge read credential (medici-finance/assay#4173, medici-finance/assay#6746). Row 5 is could-not-run (environment): an admitted host row gets an empty HOME, so the lint refuses its configuration before the evaluator runs (medici-finance/assay#7103). Status stays implemented.

Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8416 run=c24a366af368839fd3c476153b5dfe238131f86efb3debd44b57cd6765e2b5cc source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c24a366af368839fd3c476153b5dfe238131f86efb3debd44b57cd6765e2b5cc source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:a17d8a16a29ef8189556d84eddddbc8d0a9e979c23302cad18c91fd024dc60b6 opened=2026-12-04T23:26:29Z closed=2026-12-04T23:48:48Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Verification-Attestation: medici-finance/assay#8416 run=c24a366af368839fd3c476153b5dfe238131f86efb3debd44b57cd6765e2b5cc source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Independent verifier, not the implementer, on merged main at 76a42880d7402753e595157fde2d17fc79b3b292, admitted under desk-tools v1.0.98. The home is a detached worktree at that source. `deskdispatch --check-verifier` admitted it before any row (rc=0; attestation above) and again after this Evidence edit. Since afc01d2f9a24, three declared files changed. statusgen/main.go gained the record-index flag and the delivery-bind verb; the reconcile verb and the lint arm are untouched. statusgen/README.md gained 16 lines. statusgen/verifyrun.go gained the git-history flag. muhar's build mode and row selection also changed. ghfetch.go, lifecycle.go, briefv2.go, reconcile.go, reconcilefold.go and reconcilefold-mutations.json (41 mutations) are unchanged. gate: model. Risk metadata is present and every field reads no (irreversible: no).

Environment. `statusgen verifyrun --rows` split the table across two lanes.

Rows 1, 2, 3, 6, 7, 8 and 10 ran in one admitted container-netns bracket. The host opened it at 23:26:29Z, the container ran the rows, and the host closed it at 23:48:48Z. The container was verify-runner v1.0.98 (statusgen v1.0.98, go1.27.4 linux/arm64) with `--network none`, a read-only root and a read-only home mount. The open step's module cache and git history were mounted read-only, and `--user` was passed as printed.

Rows 4, 5 and 9 ran on the host (darwin/arm64, statusgen v1.0.98), from 23:49:17Z to 23:59:13Z, in one `statusgen verifyrun --rows 4,5,9 --fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --delivering-commit 8471d921ab936fefe86b69523a413bc8b2bbe17d --timeout 30m` invocation. Rows 4 and 9 need a live forge read. Row 5 writes an untracked fixture into the tree, which the bracket's tree digest refuses.

Both lanes used the same fail-first pair. The delivering commit is the merge commit of medici-finance/assay#2472, and the base is its first parent. Both lanes used the declared verifier Git environment: every GIT_* variable and SSH_ASKPASS unset, GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0 and KUBECONFIG=/dev/null. Neither lane had a forge credential in its environment. Row 5's fixture (statusgen/testdata/tmp-v2.md) was removed after the host run, so the home holds only this Evidence edit. No forge write was made.

Container attempts. The bracket took three container runs under the same receipt; only the third is landed above.

1. The first run passed only the flags the open step printed, and every Go row failed with exit 1. Under the printed `--user`, the image's HOME is `/`. verifyrun pins each admitted row's GOCACHE to the runner's own cache directory, which is then `/.cache/go-build` on the read-only root. That attempt was discarded and its witness was not landed. The fault is filed as medici-finance/assay#8422.
2. The second run was refused before any row (`refusing --witness … the file exists`, rc=2): the container still saw the previous witness file after it had been moved away. The output was re-pointed at a fresh directory.
3. The third run added only `--tmpfs /tmp --env HOME=/tmp --env GOCACHE=/tmp/go-build`, with the same receipt, mounts, image and tree digest. `statusgen verifyrun --bracket-digest` on the closed witness prints `verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`.

Credit. No row is credited yet. The landing step has not landed the bracket and its span, so `--bracket-digest --credit` cannot read verifier authorship until the desk lands this block and re-runs the check. The container rows are recorded uncredited (credit-unchecked). The host rows carry no bracket, so they are uncredited.

Row accounting. Container rows 1, 2, 3, 6, 7 and 8 pass. Each output digest was compared with the sha256 of the expected text plus a trailing newline, and these match:

- Row 1 is `suites-at-floor=3` (51393e15c6f7).
- Row 2 is `ok` (dc51b8c96c2d).
- Row 6 is the count 16 (e6c21e8d260f; floor 3).
- Row 7 is the count 15 (238903180cc1; floor 1).
- Row 8's digest is that of empty output (e3b0c44298fc).

Row 3's output carries test timings, so it is scored on exit status. Its two `grep -F` gates require `--- PASS: TestApplyCouldNotCheckExitsNonzero ` and `HTTP 401`, both from the test's own local stub. Fail-first selected no risk-bearing row in the container lane, so every Base there is not-selected. Rows 4, 5 and 9 fail on the host for the environmental causes below. Row 10 fails against a stale pinned literal.

The probes below were run after the witnessed runs, for diagnosis only.


Row 10. This row is a check-definition blocker, not a failed obligation. Its digest, sha256:f5951214ba30, is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, and probe S10 printed the same line with muhar rc=0. The pinned text `Totals: 36 caught, …` would give sha256:076108ff58b9. The harness caught all 41 mutations and the positive control, so the guards are intact; the row exits 1 only because it pins 36. The stale literal is tracked on medici-finance/assay#2852 (open 2026-12-04). medici-finance/assay#7008, the PR that amends the row, is still an open draft.

Rows 4 and 9. Both rows need a forge read credential. An admitted row's forge reads use only the run's read-only verifier credential, and verifyrun hands that credential only to a row whose command passes `--acceptance-forge`. Neither row does, so every pull-request read is could-not-check. Probe S4 shows the refusal text and its effect: derived-board/02 derives unknown, and no brief derives blocked from a label. This is tracked on medici-finance/assay#4173 (open 2026-12-04).

Row 9's fail-first base is red. At 51e4a86cb49c it prints `fold-test-failed` (base log; sha256:ffe0ce4610fd), because the fold test does not exist there. At head its digest, sha256:1a426c721ac0, is not that of `fold-test-failed`, so the head failure came from the live reconcile half; probe S9a shows the fixture half passing at head. Row 4's digest, sha256:e99a44655abd, matches none of `implemented` (59d5b5dd37b8), `verified` (672eb8316fec) or `done` (d117fa006ba9).

Row 5. verifyrun records `output does not contain "[eligibility-could-not-check] demo/01: held by rec:ingest/06"`; the exit 0 comes from the trailing `echo rc=$?`. An admitted host row runs with a fresh, empty HOME, so `statusgen --lint` finds no roster and refuses its configuration before the eligibility evaluator runs. The 2026-12-01 probes S5 and S5e showed the evaluator printing the expected NOTICE once a roster is present, and the evaluator files are unchanged since then. This is tracked on medici-finance/assay#7103 (open 2026-12-04).

Risk-bearing value. No trigger fires: risk metadata is present, every field is no, and no risk-classed path is touched. The enumeration was re-read at this source over statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go. Line numbers are unchanged since afc01d2f9a24:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:52
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:71
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:122
- perPage = 100 @ statusgen/ghfetch.go:139
- status != http.StatusOK @ statusgen/ghfetch.go:146 and :215
- reviews per_page=100 @ statusgen/ghfetch.go:210
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:84
- Version < 1 refused @ statusgen/briefv2.go:438
- openIssuePages = 20 @ statusgen/reconcilefold.go:337
- perPage = 100 @ statusgen/reconcilefold.go:351
- status != 200 @ statusgen/reconcilefold.go:359
- reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81

Ranked by blast radius, the page sizes and page caps come first, because they decide whether a read is complete. The blocking label set comes next, because it decides the blocked cell. The rest are transport constants or exit codes. None is irreversible. The tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:139 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:154), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:122 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:158), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:337 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:378), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=6 rows_total=10 (rows 1, 2, 3, 6, 7 and 8 pass in the container bracket; row 10 is check-definition: a stale pinned literal; rows 4 and 9 are could-not-run: no forge read credential in the admitted row; row 5 is could-not-run: no roster in the admitted row's empty HOME)

**VERIFY: BLOCKED** — 6 of 10 rows pass, and no row fails on delivered behaviour. Row 10 is check-definition: the harness reports `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, so every guard and the positive control are caught, but the row pins `Totals: 36 caught, …` (medici-finance/assay#2852). Rows 4 and 9 are could-not-run (environment), because admitted rows carry no forge read credential (medici-finance/assay#4173). Row 5 is could-not-run (environment), because an admitted host row gets an empty HOME, so the lint refuses its configuration before the evaluator runs (medici-finance/assay#7103). Status stays implemented.
### Non-implementer verifier re-run — blocked: rows 4 and 9 need a forge read credential, row 5 an admitted HOME roster, and row 10 cannot be scored by the witness as re-authored — 2026-12-14, assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), merged main 56d93ff7ef6413fa00fea251a7375e4a7196caad

Tree-Digest: sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:60b06f0673d39369c3593655a8a78f352cd5366249188a71a7629639d5949134
Verification-Attestation: medici-finance/assay#8831 run=be735f55a449e5e6a9f69333172f370e459d6033a25b98620b1070d93bee6714 source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=be735f55a449e5e6a9f69333172f370e459d6033a25b98620b1070d93bee6714 source=56d93ff7ef6413fa00fea251a7375e4a7196caad tree=sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4 witness=sha256:b7305899a36822be6fda2bdcd0fb8a3b8e18bda34f9d31b5d984e628d8ac6a4f opened=2026-12-14T00:17:13Z closed=2026-12-14T00:33:18Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Verification-Attestation: medici-finance/assay#8831 run=be735f55a449e5e6a9f69333172f370e459d6033a25b98620b1070d93bee6714 source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Independent verifier, not the implementer, on merged main at 56d93ff7ef6413fa00fea251a7375e4a7196caad, admitted under desk-tools v1.0.101. The home is a detached worktree at that source. `deskdispatch --check-verifier` admitted it before any row (rc=0, 00:15:37Z) and again after every run (rc=0, 00:40:25Z), with the attestation above. Since 76a42880d740, the source of the previous run, the brief's Verify row 10 was re-authored by medici-finance/assay#7008 (merge 271c04c8e55d) to assert `0 NOT CAUGHT` plus a floor of 41 caught. statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go, reconcilefold.go and reconcilefold-mutations.json (41 mutations) are unchanged since then. gate: model. Risk metadata is present and every field reads no (irreversible: no).

Environment. `statusgen verifyrun --rows` split the table across two lanes, as in the previous run.

Rows 1, 2, 3, 6, 7, 8 and 10 ran in one admitted container-netns bracket. The host opened it at 00:17:13Z with `--module-cache`, `--git-history` and `--history-out`; the container ran the rows from 00:27:59Z to 00:32:56Z; the host closed it at 00:33:18Z. The container was the pinned verify-runner v1.0.101, started by digest sha256:600a6ae0d9f4 (statusgen v1.0.101, go1.27.4 linux/arm64), with `--network none`, a read-only root and a read-only home mount. Every flag the open step printed was passed: the module cache and git history mounted read-only, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly and `--user`. The receipt and the history pack were mounted read-only. Because of medici-finance/assay#8422, the run also added `--tmpfs /tmp:exec --env HOME=/tmp --env GOCACHE=/tmp/go-build`. `statusgen verifyrun --bracket-digest` on the closed witness prints `verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`.

Rows 4, 5 and 9 ran on the host (darwin/arm64, statusgen v1.0.101) from 00:33:26Z to 00:37:21Z, in one `statusgen verifyrun --rows 4,5,9 --fail-first --dry-run --timeout 30m` invocation. The home stayed unchanged until the desk lands this block. Rows 4 and 9 need a live forge read. Row 5 writes an untracked fixture into the tree, which the bracket's tree digest refuses.

Both lanes used `--fail-first --base 51e4a86cb49c073434781b3c790ddf3c961a0341 --delivering-commit 8471d921ab936fefe86b69523a413bc8b2bbe17d`. The delivering commit is the merge commit of medici-finance/assay#2472, and the base is its first parent. Both lanes used the declared verifier Git environment: every GIT_* variable and SSH_ASKPASS unset, GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0 and KUBECONFIG=/dev/null. Neither lane had a forge credential in its environment. Row 5's fixture (statusgen/testdata/tmp-v2.md) was removed after the host run, and the home's git status then showed no change. No forge write was made.

Container attempts. The bracket took two container runs under the same receipt. Only the second is shown above.

1. The first run (00:25:46Z to 00:26:51Z) used the same flags with `--tmpfs /tmp`. Rows 7 and 8 passed, and every Go row exited 1. A probe in the same image printed `fork/exec /tmp/go-build…/statusgen.test: permission denied`. The engine mounts a plain `--tmpfs` noexec, so `go test` cannot execute its test binary. The witness was discarded and is not landed (env-fault, medici-finance/assay#8422).
2. The second run (above) changed only `--tmpfs /tmp` to `--tmpfs /tmp:exec`. The receipt, mounts, image and tree digest were the same.

Credit. No row is credited yet. `--bracket-digest --credit --source 56d93ff7ef6413fa00fea251a7375e4a7196caad` on the closed witness outside the home prints `credit=could-not-check` (`--credit needs a --witness file inside a git work tree`). It can be re-checked only after the desk lands this block. The host rows carry no bracket, so they are uncredited.

Row accounting. Container rows 1, 2, 3, 6, 7 and 8 pass. Each output digest was compared with the sha256 of the expected text plus a trailing newline, and these match:

- Row 1 is `suites-at-floor=3` (51393e15c6f7).
- Row 2 is `ok` (dc51b8c96c2d).
- Row 6 is the count 16 (e6c21e8d260f; floor 3).
- Row 7 is the count 15 (238903180cc1; floor 1).
- Row 8's digest is that of empty output (e3b0c44298fc).

Row 3's output includes test timings, so it is scored on exit status. Its two `grep -F` gates require `--- PASS: TestApplyCouldNotCheckExitsNonzero ` and `HTTP 401`, and the probe in the same image printed both from the test's own local fake forge (`HTTP 401: Bad credentials; nothing written`). Fail-first selected no risk-bearing row in the container lane, so every Base there is not-selected.

The probes below were run after the witnessed runs, for diagnosis only.


Row 10. The command met its delivered Expect, but the witness records fail; this is a check-definition blocker, not a failed obligation. The row exited 0, and its output digest, sha256:f5951214ba30, is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. The command's own floor check (N ≥ 41 and `0 NOT CAUGHT`) was therefore met, and every guard and the positive control were caught. verifyrun records `fail exit=0` with `no output line equals "Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate."`. Its parser (statusgen/verifyrun.go, the `output is` convention at lines 462 to 464 and 513 to 515) treats the backticked Expect text as a literal line, and the letter N in it as text. The `≥ 41` clause would also be read against the last integer on the last line, which here is 0. The re-authored Expect from medici-finance/assay#7008 therefore cannot be scored pass by the witness, whatever the harness prints. Closure refuses the row until the Expect is restated, for example as an exit-0 obligation with the line quoted without the `output is` form.

Rows 4 and 9. Both rows need a forge read credential. An admitted row's forge reads use only the run's read-only verifier credential, and verifyrun hands that credential only to a row whose command passes `--acceptance-forge`. Neither row does, so every pull-request read is could-not-check. Probe S4 shows the refusal text and its effect: derived-board/02 derives unknown, and no brief derives blocked from a label. This is tracked on medici-finance/assay#4173 (open on 2026-12-14). Row 4's digest, sha256:8d4c6844f2a1, matches none of `implemented` (59d5b5dd37b8), `verified` (672eb8316fec) or `done` (d117fa006ba9). Row 9's fail-first base is red: at 51e4a86cb49c it prints `fold-test-failed` (base log; sha256:ffe0ce4610fd), because the fold test does not exist there. At head its digest, sha256:916abcb10fbd, is not that of `fold-test-failed`, so the head failure came from the live reconcile half; probe S9a shows the fixture half passing at head.

Row 5. verifyrun records `output does not contain "[eligibility-could-not-check] demo/01: held by rec:ingest/06"`, and the exit 0 comes from the trailing `echo rc=$?`. An admitted host row runs with a fresh, empty HOME, so `statusgen --lint` finds no roster and refuses its configuration before the eligibility evaluator runs (probe S5). This is tracked on medici-finance/assay#7103 (open on 2026-12-14).

Risk-bearing value. No trigger fires: risk metadata is present, every field is no, and no risk-classed path is touched. The enumeration was re-read at this source over statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go. Line numbers are unchanged since 76a42880d740:

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:52
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:71
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:122
- perPage = 100 @ statusgen/ghfetch.go:139
- status != http.StatusOK @ statusgen/ghfetch.go:146 and :215
- reviews per_page=100 @ statusgen/ghfetch.go:210
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:84
- Version < 1 refused @ statusgen/briefv2.go:438
- openIssuePages = 20 @ statusgen/reconcilefold.go:337
- perPage = 100 @ statusgen/reconcilefold.go:351
- status != 200 @ statusgen/reconcilefold.go:359
- reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81
- the row 10 caught floor 41, a literal in the brief's Verify row 10

The page sizes and page caps rank first because they decide whether a read is complete. The blocking label set comes next because it decides the blocked cell. The rest are transport constants or exit codes. None is irreversible: the tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:139 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:154), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:122 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:158), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:337 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:378), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=6 rows_total=10 (rows 1, 2, 3, 6, 7 and 8 pass in the container bracket; row 10 is check-definition: the command met its Expect, but the witness reads the Expect's N placeholder literally; rows 4 and 9 are could-not-run because the admitted row has no forge read credential; row 5 is could-not-run because the admitted row's empty HOME has no roster)

**VERIFY: BLOCKED** — 6 of 10 rows pass, and no row fails on delivered behaviour. Row 10 is check-definition: the harness prints `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.` and the command exits 0, so every guard and the positive control are caught. verifyrun still records the row as failed because it reads the re-authored Expect (medici-finance/assay#7008) `Totals: N caught, …` as a literal line. Rows 4 and 9 are could-not-run (environment), because admitted rows carry no forge read credential (medici-finance/assay#4173). Row 5 is could-not-run (environment), because an admitted host row gets an empty HOME, so the lint refuses its configuration before the evaluator runs (medici-finance/assay#7103). Status stays implemented.

### Non-implementer verifier re-run — VERIFY: FAIL as the witness grades it (rows 4, 5, 9 and 10 fail on check-definition or row-environment causes; no delivered-behaviour defect observed) — 2026-12-18, assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), merged main cc23629afd1dcb132ebc59674cbcd84214de8e52

Tree-Digest: sha256:b450fd4c7ec7a0ac1d6c87323d72b416682b9bab7d0d1ef6c2161f6f1899fb96
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9195 run=bb7b7c673980d1dee65d54b9da3ad7da730c736c481d0844cfccdaff7e4c5eab source=cc23629afd1dcb132ebc59674cbcd84214de8e52 brief=docs/streams/derived-board/brief-03-reconcile-derivation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bb7b7c673980d1dee65d54b9da3ad7da730c736c481d0844cfccdaff7e4c5eab source=cc23629afd1dcb132ebc59674cbcd84214de8e52 tree=sha256:b450fd4c7ec7a0ac1d6c87323d72b416682b9bab7d0d1ef6c2161f6f1899fb96 witness=sha256:362cb7ff71ed25bbac5eea01678a8ae937b3cf097ea66b7f87ae91c0f32efbc7 opened=2026-12-18T17:02:32Z closed=2026-12-18T17:51:51Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Independent verifier, not the implementer, on merged main at cc23629afd1dcb132ebc59674cbcd84214de8e52, admitted under desk-tools v1.0.104 (attestation medici-finance/assay#9195). The home is a detached worktree at that source. `deskdispatch --check-verifier` admitted it before any row (rc=0) and again after this Evidence edit (rc=0), with the attestation above. gate: model. Risk metadata is present and every field reads no (irreversible: no), so fail-first was not taken. Rows are graded below exactly as the witness grades them; the cause of each failed row is given as context and does not change its grade.

Changed inputs since 56d93ff7ef64, the source of the previous run. statusgen/ghfetch.go gained admitPulls and defaultBranchMerge: a pull merged into a base other than the default branch is no longer a delivery, and a merged pull with no base or default branch makes the whole list could-not-check (medici-finance/assay#8886). In statusgen/reconcilefold.go the held-row refusal now reads the Verify table and the run; the matching mutation in reconcilefold-mutations.json was updated, and the spec still holds 41 mutations. statusgen/reconcilebackfill.go and statusgen/README.md changed; lifecycle.go, briefv2.go and reconcile.go did not. In verifyrun, admitted rows now get a forge read only through one default-deny lane that a row opts into with a host:forge-read Env cell (medici-finance/assay#4274); admitted host rows get the keys-only roster copy (medici-finance/assay#7103); and an Expect `output is` span holding a bare count followed by "or more" is read as a floor (medici-finance/assay#1702).

Environment. All ten rows ran in one admitted container-netns bracket. The host opened it at 17:02:32Z with `--module-cache` (a new empty directory outside the home), `--git-history` and `--roster-copy`; the container ran the rows from 17:20:02Z to 17:51:34Z; the host closed it at 17:51:51Z. The container was the pinned verify-runner image, started by digest sha256:41fdda8a038c (statusgen v1.0.104, go1.27.4 linux/arm64), with `--pull never`, `--network none`, a read-only root and a read-only home mount; the receipt was mounted read-only. Every flag the open step printed was passed: the module cache, roster copy and git history mounted read-only, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly and `--user`. Because of medici-finance/assay#8422, the run also added `--tmpfs /tmp:exec --env HOME=/tmp --env GOCACHE=/tmp/go-build`. Both host steps used the declared verifier Git environment (every GIT_* variable and SSH_ASKPASS unset, GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0) and KUBECONFIG=/dev/null. No forge credential was in the row environment. `statusgen verifyrun --bracket-digest` on the closed witness prints `verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`. The home's git status was clean after the run. No forge write was made.

Credit. No row is credited yet. `--bracket-digest --credit --source cc23629afd1dcb132ebc59674cbcd84214de8e52` on the closed witness outside the home prints `credit=could-not-check` (`--credit needs a --witness file inside a git work tree`). It can be re-checked only after the desk lands this block.

Row accounting, as the witness grades it: rows 1, 2, 3, 6, 7 and 8 pass; rows 4, 5, 9 and 10 fail. The passing output digests were compared with the sha256 of the expected text plus a trailing newline, and match:

- Row 1 is `suites-at-floor=3` (51393e15c6f7).
- Row 2 is `ok` (dc51b8c96c2d).
- Row 6 is the count 16 (e6c21e8d260f; floor 3).
- Row 7 is the count 15 (238903180cc1; floor 1).
- Row 8's digest is that of empty output (e3b0c44298fc).

Row 3's output carries test timings, so it is scored on exit status; its two `grep -F` gates require `--- PASS: TestApplyCouldNotCheckExitsNonzero ` and `HTTP 401` from the test's local fake forge.

Failed rows and their causes:

- Row 4 fails, exit 1. The row environment gives the command no forge read: the container lane has no network, and the row declares no host:forge-read lane. Probe S4 shows the engine reporting that honestly rather than printing a quiet negative: lookedAt false, 71 unread reads, the first `could-not-check the open-issues read: HTTP transport error … network is unreachable`, and derived-board/02 derives unknown. This is a row-environment and check-definition cause, not a delivered defect; the online read-only lane for this row is tracked on medici-finance/assay#4173.
- Row 9 fails, exit 1. Its digest, sha256:1320ce0c7506, is not that of `fold-test-failed` (ffe0ce4610fd), so the fixture half (TestFoldWiresAllInputs) passed and the failure came from the live reconcile half, which needs the same forge read as row 4 (medici-finance/assay#4173).
- Row 5 fails, exit 0 (from the trailing `echo rc=$?`), and the output does not contain the eligibility notice. The row first writes testdata/tmp-v2.md into the admitted tree, which the container lane mounts read-only, so the `printf` redirect fails and the `&&` skips `go run . --lint` (probe P5: `Read-only file system`). This is a stale row over intact work: the written file sits outside testdata/v2-smoke, which is the root the lint reads, so the write contributes nothing to the check and only stops it running in an admitted lane. The repair is to the row, not the code.
- Row 10 fails, exit 0. Its digest, sha256:f5951214ba30, is the sha256 of `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, so the command's own floor check (0 NOT CAUGHT and at least 41 caught) was met, every guard and the positive control were caught, and the command exited 0. The witness records `no output line equals "Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate."`: it reads the backticked Expect span as a literal line with N as text. The medici-finance/assay#1702 floor reading covers only a bare count followed by "or more", so it does not reach this cell. This is a check-definition cause; the row's history is on medici-finance/assay#2852.

The probes below ran after the witnessed run, in the same image with the same mounts and flags but outside the admission bracket, for diagnosis only.


Risk-bearing value. No trigger fires: risk metadata is present, every field is no, and no risk-classed path is touched. The enumeration was re-read at this source over statusgen/ghfetch.go, reconcile.go, lifecycle.go, briefv2.go and reconcilefold.go; the new admitPulls and defaultBranchMerge code adds no literal.

- githubAPIBase = "https://api.github.com" @ statusgen/ghfetch.go:52
- http.Client Timeout = 30 * time.Second @ statusgen/ghfetch.go:71
- fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:167
- perPage = 100 @ statusgen/ghfetch.go:185
- status != http.StatusOK @ statusgen/ghfetch.go:192 and :268
- reviews per_page=100 @ statusgen/ghfetch.go:263
- blockingIssueLabels @ statusgen/lifecycle.go:160
- uuidV4Re @ statusgen/briefv2.go:84
- Version < 1 refused @ statusgen/briefv2.go:438
- openIssuePages = 20 @ statusgen/reconcilefold.go:337
- perPage = 100 @ statusgen/reconcilefold.go:351
- status != 200 @ statusgen/reconcilefold.go:359
- reconcileOK = 0, reconcileUsageErr = 2, reconcileCouldNotCheck = 3 @ statusgen/reconcile.go:76, :77, :81
- the row 10 caught floor 41, a literal in the brief's Verify row 10

The page sizes and page caps rank first because they decide whether a read is complete; the blocking label set comes next because it decides the blocked cell; the rest are transport constants or exit codes. None is irreversible: the tool only reads, and `reconcile --apply` writes README Status cells in a working tree, so an edit and a redeploy undo any of them.

RISK-VALUE: DERIVED — perPage = 100 @ statusgen/ghfetch.go:185 — the GitHub REST maximum per_page for the pulls list; completeness is decided by a short page (statusgen/ghfetch.go:200), so a smaller value only costs calls.
RISK-VALUE: DERIVED — fetchAllPullsMaxPages = 1000 @ statusgen/ghfetch.go:167 — a non-termination bound; reaching it returns lookedAt=false (statusgen/ghfetch.go:208), so any value fails closed.
RISK-VALUE: DERIVED — openIssuePages = 20 @ statusgen/reconcilefold.go:337 — a full last page at the cap returns lookedAt=false (statusgen/reconcilefold.go:378), so the value fails closed at any repository size.
RISK-VALUE: DERIVED — blockingIssueLabels = {question, needs-decision, help wanted} @ statusgen/lifecycle.go:160 — equal to the label set of the blocked row in docs/streams/derived-board/spec.md §2.

rows_passed=6 rows_total=10 (rows 1, 2, 3, 6, 7 and 8 pass; rows 4, 5, 9 and 10 fail as the witness grades them)

**VERIFY: FAIL** — rows 4, 5, 9 and 10 fail in the witness. Rows 4 and 9 fail because the row environment has no forge read (medici-finance/assay#4173); row 5 fails because it writes an unused fixture into the read-only admitted tree; row 10 fails because the witness reads the Expect's N as literal text, though the harness printed `Totals: 41 caught, 0 NOT CAUGHT, 0 could-not-mutate.` (medici-finance/assay#2852). Each failure is a check-definition or row-environment cause; no observed output contradicts the delivered behaviour. Status stays implemented.

## Review
Gate: model. Reviewer records verdict + date in the stream README table.
Reviewer questions: (1) find one input combination where the engine prints a negative
without `lookedAt=true` — if you can, the brief is not done; (2) is the precedence table
in `lifecycle.go` identical to spec §2?
