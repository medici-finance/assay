---
brief: assay:assay:verifyrun-services:03
title: Disposable PostgreSQL lane for tagged rows in the witness Job
why: "Rows that need PostgreSQL (graph-execution/41 rows 1, 2, 4, 5 and 8 among them) are could-not-run in every admitted run, so the work they test can be shown in CI but never credited. A per-row server inside the run's own loopback-only namespace lets those rows run and be credited without widening the boundary."
wave: 2
depends: ["verifyrun-services/01", "verifyrun-services/02"]
unblocks: ["verifyrun-services/05"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Starts a process and injects a generated database credential inside admitted rows. The human confirms the lane is reachable only in the witness Job with the explicit flag, fails closed everywhere else, tears down every server, and keeps the credential out of every record."
decision-trigger: creation
decision-issue: 8271
ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427432320"
design: DR-verifyrun-pg-lane
issues: []
outcome: none
schema: brief-v2
version: 2
authored: 2026-12-03 by the-desk (assay:author-brief)
sources:
  - docs/streams/verifyrun-services/README.md (stream spec)
  - docs/proposals/verifyrun-disposable-postgres/README.md (Implementation stages, stage 3; Recommended shape steps 2 to 7; Threat model; Tests to write first)
  - "D2 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387005341"
  - "D3 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239"
  - "D3 clarification: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387431495"
  - "D5 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387390762"
  - "D4 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387134448"
  - freshness-checked 2026-12-03 @ 99918498be (origin/main)
exec-tier: strong
exec-tier-why: "Process lifecycle inside nested namespaces, fail-closed classification on every path, and a credential that must never reach a record."
domain: complicated
consumers:
  - "statusgen/verifyrun.go (the --service-lane flag, the lane choke point, the witness Result cell): fixed-here"
  - "statusgen/netns.go: out-of-scope (read only: netnsWrapperArgv stays the only network-namespace argv builder, so this brief does not edit the file)"
  - "images/verify-runner/witness.sh (the brief-run verifyrun command line only): fixed-here"
  - "statusgen/verifyrun-netns-mutations.json: fixed-here"
  - "docs/verify-row-strength.md (\"What an admitted row can reach\", :307-324, the allow-list statement statusgen/verifieradmission.go:214-216 relies on): fixed-here"
  - "span lines for service evidence: out-of-scope (D4=A; the span-lines proposal, open decision O1)"
  - "the plain host lane and the host container-netns lane: out-of-scope (D3; tagged rows stay could-not-check there)"
files:
    - statusgen/verifyrun.go
    - statusgen/verifyrun-netns-mutations.json
    - images/verify-runner/witness.sh
    - docs/verify-row-strength.md
    - statusgen/
checks:
  - id: "1"
    class: host
    tags: [mutation]
    run: |-
      cd statusgen && T=$(mktemp -d) || exit 1
      trap 'rm -rf "$T"' 0
      t() { n=$1; p=$2; x=$3; shift 3; GOWORK=off go test "$@" "$p" -count=1 -timeout 300s -v -run "$x" > "$T/o" 2>&1; echo "$n rc=$?"; grep -E '^--- ' "$T/o" | sed "s/^/$n: /"; }
      cut() { [ "$(grep -cF -- "$2" "$1")" = 1 ] || { echo "COULD-NOT-CHECK: the line to change is not in $1 once"; exit 3; }
        O=$2 N=$3 awk '{ i = index($0, ENVIRON["O"]); if (i) $0 = substr($0, 1, i-1) ENVIRON["N"] substr($0, i + length(ENVIRON["O"])); print }' "$1" > "$T/cut.go"
        printf '{"Replace":{"%s":"%s"}}' "$PWD/$1" "$T/cut.go" > "$T/ov.json"; }
      ok() { for x; do grep -q "^--- PASS: $x " "$T/o" || { echo "$x does not pass"; exit 1; }; done; }
      t statusgen ./cli '^TestTheTestDatabaseOfAnAdmittedRunStandsInAPod$'
      ok TestTheTestDatabaseOfAnAdmittedRunStandsInAPod
      t record ./runner '^TestOrderedHostWithDisposablePostgres$'
      ok TestOrderedHostWithDisposablePostgres
      cd ../tools/desk || exit 1
      t witness.sh ./internal/deskkit '^(TestVerifyRunnerServesPostgres)$'
      ok TestVerifyRunnerServesPostgres
      cd ../../statusgen || exit 1
      cut cli/run.go 'r.InPod = []string{"disposable-postgres"}' 'r.InPod = nil'
      t 'this machine answers' ./cli '^TestTheTestDatabaseOfAnAdmittedRunStandsInAPod$' -overlay "$T/ov.json"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: statusgen rc=0}
      - {kind: stdout, op: regex, value: '(?m)^statusgen: --- PASS: TestTheTestDatabaseOfAnAdmittedRunStandsInAPod '}
      - {kind: lines, op: contains, value: record rc=0}
      - {kind: stdout, op: regex, value: '(?m)^record: --- PASS: TestOrderedHostWithDisposablePostgres '}
      - {kind: lines, op: contains, value: this machine answers rc=1}
      - {kind: stdout, op: regex, value: '(?m)^this machine answers: --- FAIL: TestTheTestDatabaseOfAnAdmittedRunStandsInAPod '}
      - {kind: lines, op: contains, value: witness.sh rc=0}
      - {kind: stdout, op: regex, value: '(?m)^witness\.sh: --- PASS: TestVerifyRunnerServesPostgres '}
      - {kind: exit, op: unknown, value: "3"}
    text: 'each named test prints its own PASS. An admitted run on the machine itself refuses a check that needs the test database, before anything starts (this took the place of the `--service-lane` flag); the record of a check that ran in the pod names the sealed sandbox (this took the place of the witness cell). Mutations: accept the flag alone, which is now to let the machine answer, and the command plants it itself; drop the witness cell, which is now to leave the sandbox out of the record, and TestOrderedHostWithDisposablePostgres must fail. TestPodRun, a whole run in a pod, needs a sandbox of its own and skips inside the sandbox of a check. The CI job `statusgen-sandbox` runs it, and a missing sandbox is a failure there'
  - id: "2"
    class: ci
    tags: [mutation]
    run: |-
      out=$(mktemp) || exit 1
      trap 'rm -f "$out"' 0
      test_one() {
        GOWORK=off go -C "$1" test "$2" -run "^$3\$" -count=1 -v > "$out" 2>&1 || { cat "$out"; exit 1; }
        grep -F -- "--- PASS: $3 (" "$out" || exit 1
      }
      test_one statusgen ./runner TestServiceLaneFailsClosed
      test_one statusgen ./cli TestServiceHook
      test_one tools/desk ./internal/deskkit TestVerifyRunnerServesPostgres
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'each named test prints its own PASS. A failed `initdb`, a failed start, a server that does not answer on its port, the plain host lane, the sandbox without an admitted service hook even when the nested `unshare` succeeds, and a refused nested `unshare` each give could-not-check. Missing binaries and a readiness timeout have no case of their own: the nearest are the failed start and the wrong port. Mutations: map any of them to pass or run without the lane; allow the plain host lane; infer the lane from a successful nested `unshare`; start the server without the nested namespace; each must fail at least one of the named tests'
  - id: "3"
    class: ci
    tags: [mutation]
    run: |-
      out=$(mktemp) || exit 1
      trap 'rm -f "$out"' 0
      test_one() {
        GOWORK=off go -C "$1" test "$2" -run "^$3\$" -count=1 -v > "$out" 2>&1 || { cat "$out"; exit 1; }
        grep -F -- "--- PASS: $3 (" "$out" || exit 1
      }
      test_one statusgen ./runner TestServiceLaneInjectsTaggedOnly
      test_one statusgen . TestServiceInputGeneratedOriginAndPassword
      test_one tools/desk ./internal/deskkit TestVerifyRunnerServesPostgres
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'each named test prints its own PASS. A tagged row receives a generated DSN in the `pgtest.Parse` shape; an untagged row in the same run receives none; a bare `service:disposable-postgres` row gets no server; on a tagged row the generated DSN replaces an inherited one and its origin is `generated`; mutations: inject for every row; start the lane on a bare tag; let the inherited DSN win; each must fail at least one of the named tests'
  - id: "4"
    class: ci
    tags: [mutation]
    run: |-
      out=$(mktemp) || exit 1
      trap 'rm -f "$out"' 0
      test_one() {
        GOWORK=off go -C "$1" test "$2" -run "^$3\$" -count=1 -v > "$out" 2>&1 || { cat "$out"; exit 1; }
        grep -F -- "--- PASS: $3 (" "$out" || exit 1
      }
      test_one statusgen ./runner TestServiceLaneTeardown
      test_one statusgen ./runner TestServiceLaneSerializes
      test_one tools/desk ./internal/deskkit TestServiceLaneSurvivor
      test_one tools/desk ./internal/deskkit TestVerifyRunnerServesPostgres
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'each named test prints its own PASS. Teardown leaves no server process and no data directory after a passing, a failing and a timed-out row; a surviving server process makes the row could-not-check and withdraws a passing verdict; mutations: skip teardown on failure or timeout; ignore survivors; leave the data directory behind; each must fail at least one of the named tests'
  - id: "5"
    class: ci
    tags: [mutation]
    run: |-
      out=$(mktemp) || exit 1
      trap 'rm -f "$out"' 0
      test_one() {
        GOWORK=off go -C "$1" test "$2" -run "^$3\$" -count=1 -v > "$out" 2>&1 || { cat "$out"; exit 1; }
        grep -F -- "--- PASS: $3 (" "$out" || exit 1
      }
      test_one statusgen ./runner TestServiceLaneSerializes
      test_one statusgen ./runner TestFreshService
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'each named test prints its own PASS. While a tagged row''s server is up no other row starts; the next row starts only after teardown is confirmed; mutation: start the next row before teardown completes, and at least one of the named tests must fail'
  - id: "6"
    class: ci
    tags: [mutation]
    run: |-
      out=$(mktemp) || exit 1
      trap 'rm -f "$out"' 0
      test_one() {
        GOWORK=off go -C "$1" test "$2" -run "^$3\$" -count=1 -v > "$out" 2>&1 || { cat "$out"; exit 1; }
        grep -F -- "--- PASS: $3 (" "$out" || exit 1
      }
      test_one statusgen . TestServiceInputGeneratedOriginAndPassword
      test_one tools/desk ./internal/deskkit TestVerifyRunnerServesPostgres
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'each named test prints its own PASS. A row that echoes its DSN and its password leaves neither of them in the captured output, the output-hash input, the witness or stderr; the fixture role is created `NOSUPERUSER`; mutations: remove one value from the redaction set; grant `SUPERUSER`; each must fail at least one of the named tests'
  - id: "7"
    class: ci
    tags: [mutation]
    run: |-
      out=$(mktemp) || exit 1
      trap 'rm -f "$out"' 0
      test_one() {
        GOWORK=off go -C "$1" test "$2" -run "^$3\$" -count=1 -v > "$out" 2>&1 || { cat "$out"; exit 1; }
        grep -F -- "--- PASS: $3 (" "$out" || exit 1
      }
      test_one tools/desk ./internal/deskkit TestVerifyRunnerServesPostgres
      test_one statusgen ./wiring TestWitnessHandOff
      test_one statusgen ./cli TestServiceHook
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'The ordered witness invokes the service hook only after admission and namespace entry. Starting PostgreSQL before isolation, skipping the hook or granting it to the wrong order must fail.'
  - id: "8"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: |-
      PATH=$PATH:/usr/lib/postgresql/15/bin; u=$ASSAY_TEST_POSTGRES_DSN
      [ -n "$u" ] && command -v psql > /dev/null || { echo 'could not check: no address or no psql'; exit 6; }
      export PGCONNECT_TIMEOUT=5 LC_ALL=C; r=${u#*://}; r=${r%%:*}; p=${u##*127.0.0.1:}; p=${p%%/*}
      psql -X -w -tA "$u" -c "SELECT 'role ' || current_user || ', superuser ' || (SELECT rolsuper FROM pg_roles WHERE rolname = current_user) || ', listens on ' || current_setting('listen_addresses')" || exit 1
      open() { timeout 5 bash -c "exec 3<>/dev/tcp/$1/$p" 2> /dev/null; }
      open 127.0.0.1 || { echo 'could not check: its own address does not answer this way'; exit 6; }
      n=0; for a in 127.0.0.2 $(awk '/32 host LOCAL/ { print a } { a = $2 }' /proc/net/fib_trie | sort -u | grep -v '^127\.0\.0\.1$'); do
        if open "$a"; then echo "it answers on $a"; exit 1; fi; n=$((n+1)); done
      [ "$n" -ge 1 ] && echo 'no other address answers'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: exit, op: unknown, value: "6"}
      - {kind: lines, op: contains, value: 'role check_run, superuser false, listens on 127.0.0.1'}
      - {kind: lines, op: contains, value: no other address answers}
    needs: [database]
    text: 'and named PASS, run inside the witness Job image with the brief-01 binaries; fail-first: absent at the base. A tagged row''s DSN connects as the fixture role; from the runner''s own namespace the server''s port is refused while the row runs; after teardown no `postgres` process and no data directory remain; mutation: listen on a non-loopback address, and the named test must fail'
  - id: "9"
    class: service
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: |-
      PATH=$PATH:/usr/lib/postgresql/15/bin; u=$ASSAY_TEST_POSTGRES_DSN
      [ -n "$u" ] && command -v psql > /dev/null || { echo 'could not check: no address or no psql'; exit 6; }
      export PGCONNECT_TIMEOUT=5 LC_ALL=C; r=${u#*://}; r=${r%%:*}; p=${u##*127.0.0.1:}; p=${p%%/*}
      s=$(awk '$NF ~ /\/\.s\.PGSQL\.'"$p"'$/ { print $NF; exit }' /proc/net/unix); s=${s%/*}
      [ -n "$s" ] || { echo 'could not check: the socket of the server is not seen'; exit 6; }
      for h in "$s" 127.0.0.1; do for w in "$r" vr_probe; do for k in wrong none; do
        if [ $k = wrong ]; then e=$(PGPASSWORD=wrong-password-0123456789 psql -X -w -h "$h" -p "$p" -U "$w" -d postgres -c 'SELECT 1' 2>&1); else e=$(env -u PGPASSWORD PGPASSFILE=/dev/null psql -X -w -h "$h" -p "$p" -U "$w" -d postgres -c 'SELECT 1' 2>&1); fi
        [ $? = 0 ] && { echo "$w came in over $h, password $k"; exit 1; }
        case "$k $e" in "wrong "*'password authentication failed'*|"none "*'no password supplied'*) echo "refused: $w, password $k" ;; *) echo "could not check: $w, $k: $e"; exit 6 ;; esac
      done; done; done | sort | uniq -c | sed 's/^ *//'
      [ "${PIPESTATUS[0]}" = 0 ] || exit "${PIPESTATUS[0]}"
      [ ! -e "$s/pw" ] && psql -X -w -tA "$u" -c "SELECT 'its own address comes in'"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: exit, op: unknown, value: "6"}
      - {kind: lines, op: contains, value: '2 refused: check_run, password wrong'}
      - {kind: lines, op: contains, value: '2 refused: check_run, password none'}
      - {kind: lines, op: contains, value: '2 refused: vr_probe, password wrong'}
      - {kind: lines, op: contains, value: '2 refused: vr_probe, password none'}
      - {kind: lines, op: contains, value: its own address comes in}
    needs: [database]
    text: 'and named PASS, run inside the witness Job image with the brief-01 binaries; fail-first: absent at the base. While a tagged row''s server is up, a connection as the fixture role or the bootstrap superuser with a wrong password, and one with no password, are each refused, over the Unix socket and over loopback; the row''s own DSN still connects; mutation: create the cluster with `initdb`''s default client authentication, and the named test must fail'
  - id: "10"
    class: ci
    run: |-
      out=$(mktemp) || exit 1
      trap 'rm -f "$out"' 0
      test_one() {
        GOWORK=off go -C "$1" test "$2" -run "^$3\$" -count=1 -v > "$out" 2>&1 || { cat "$out"; exit 1; }
        grep -F -- "--- PASS: $3 (" "$out" || exit 1
      }
      test_one statusgen ./runner TestOnlyLoopback
      test_one statusgen ./runner TestOnlyInAPod
      test_one statusgen ./runner TestAPodAnswersOnlyForWhatItHas
      test_one statusgen ./runner TestAPodReadsOnlyWhatWasOrdered
      test_one statusgen ./runner TestAccept
      test_one statusgen ./runner TestOrderedHostWithDisposablePostgres
      test_one statusgen ./cli TestTheTestDatabaseOfAnAdmittedRunStandsInAPod
      test_one statusgen ./wiring TestWitnessKeyRefusals
      test_one statusgen ./wiring TestWitnessForgedReport
      test_one statusgen ./wiring TestWitnessEnvAllowList
      test_one statusgen ./runner TestAGrantReachesOnlyItsCheck
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'each existing test is run alone and prints its own named PASS; the namespace proof, the sandbox modes, the receipt and the untagged-row scrub are unchanged. TestPodRun and TestGrantedVariable cover the same ground with a real sandbox. They need one of their own and skip inside the sandbox of a check, so they are not named here. The CI job `statusgen-sandbox` runs both, and a missing sandbox is a failure there'
  - id: "11"
    class: ci
    run: '(f=docs/streams/verifyrun-services/brief-03-disposable-postgresql-lane-in-the-witness-job.md && m=524d6f3939b635e0ee49faf1c012e3ce923d3157 && git merge-base --is-ancestor "$m" HEAD && b=f7abbd14bedf5a12d31aa4f4dac7671a0f6a026a && test "$(git rev-parse "$m^1")" = "$b" && d=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m" && cp "$f" "$d/src/$f" && git -C "$d/src" add -- "$f" && t=$(git -C "$d/src" write-tree) && c=$(git -C "$d/src" -c user.name=replay -c user.email=replay@example.invalid commit-tree "$t" -p "$b" -m replay) && git -C "$d/src" checkout --quiet --detach "$c" && statusgen --root "$d/src" --consumers --brief verifyrun-services/03 --delivery "$c" --base "$b" > "$d/log" && grep -F ''summary: 4 corroborated, 0 disproved, 3 unchecked,'' "$d/log")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and the printed summary `4 corroborated, 0 disproved, 3 unchecked`; fixed-here sites and follow-up references corroborate; the three out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved
  - id: "12"
    class: host
    tags: [mutation]
    run: |-
      s=docs/streams/verifyrun-services
      f=$s/brief-03-disposable-postgresql-lane-in-the-witness-job.md
      m=524d6f3939b635e0ee49faf1c012e3ce923d3157
      grep -Fx 'ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427432320"' "$f" || exit 1
      git merge-base --is-ancestor "$m" HEAD || { echo 'the delivery is not in this commit'; exit 1; }
      base=$(git merge-base "$m^1" "$m^2") && d=$(mktemp -d) && d=$(cd "$d" && pwd -P) || exit 1
      trap 'rm -rf "$d"' 0
      g() { git -C "$d/src" -c user.name=replay -c user.email=replay@example.invalid -c commit.gpgsign=false "$@"; }
      replay() {
        cp "$f" "$d/src/$f" && g add -- "$f" && g commit --quiet -m replay || { echo "$1: no replay"; exit 1; }
        statusgen --root "$d/src" --lint --diff-base "$base" > "$d/log" 2>&1
        echo "$1 rc=$?"; grep -E '^(PROBLEM|LINT): ' "$d/log" | sed "s/^/$1: /"
      }
      git clone --quiet --shared --no-checkout . "$d/src" && g update-ref refs/remotes/origin/main "$m^1" || exit 1
      g checkout --quiet --detach "$m^2" && replay 'with the work'
      g checkout --quiet --detach "$base" && g checkout --quiet "$m^2" -- "$s/README.md" && replay 'without the work'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'with the work rc=0'}
      - {kind: lines, op: contains, value: 'with the work: LINT: PASS'}
      - {kind: lines, op: contains, value: 'without the work rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^without the work: PROBLEM: verifyrun-services/03 \(statusgen/verifyrun-netns-mutations\.json: fixed-here\): '}
    text: 'the lint of the delivered branch is replayed against its base, with the brief as it stands now, and brings no problem: `LINT: PASS`. The brief as it was delivered called `statusgen/netns.go` `fixed-here`, which the delivery did not change; its consumers line has said out-of-scope since, and with the old line this check fails. The command then plants the fault itself: the same brief and the same delivered board row on the base, without the work. There the lint must fail and name a file that the work was to change'
  - id: F2
    class: model
    target: 'Do checks 1, 8 and 9 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: mutations: accept the flag alone; drop the witness cell; each must fail the named test. Check 8: mutation: listen on a non-loopback address, and the named test must fail. Check 9: mutation: create the cluster with `initdb`''s default client authentication, and the named test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F3
    class: model
    target: 'Do checks 2, 3, 4, 5, 6 and 7 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 2: mutations: map any of them to pass or run without the lane; allow the plain host lane; infer the lane from a successful nested `unshare`; start the server without the nested namespace; each must fail the named test. Check 3: mutations: inject for every row; start the lane on a bare tag; let the inherited DSN win; each must fail the named test. Check 4: mutations: skip teardown on failure or timeout; ignore survivors; each must fail the named test. Check 5: mutation: start the next row before teardown completes, and the named test must fail. Check 6: mutations: remove one value from the redaction set; grant `SUPERUSER`; each must fail the named test. Check 7: mutation: start the server before the helper, and the named test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 03 — Disposable PostgreSQL lane for tagged rows in the witness Job

## Context

files: statusgen/verifyrun.go, statusgen/verifyrun-netns-mutations.json, images/verify-runner/witness.sh, docs/verify-row-strength.md, statusgen/ (new test files only)

facts:
- The witness Job enters `unshare --user --map-root-user --net` once, behind statusgen's
  `__verifyrun-netns` helper, and runs `verifyrun --sandbox container-netns` inside it
  (`images/verify-runner/witness.sh:146`-`:153`; the brief-run command at `:307`-`:309`).
- `netnsWrapperArgv` (`statusgen/netns.go:68`) is the one place a network-namespace argv is built.
- In container-netns mode verifyrun runs `loopbackOnlyPrecheck`
  (`statusgen/verifysandbox.go:89`) once and runs every row in the container's single
  namespace (`runWitnessesSandboxed`, `statusgen/verifyrun.go:1774`).
- The `--sandbox` flag is defined at `statusgen/verifyrun.go:2530`. The Result cell carries
  `sandbox=<mode>` (`:231`).
- The host container-netns lane passes the same `--sandbox container-netns`, so that flag
  cannot select the lane. A host container with `seccomp=unconfined` already appears in
  this tree (`statusgen/testdata/heldscope-4294/brief-02.md`), so a successful nested
  `unshare` cannot select it either (design page, "The Job-only signal").
- Brief 02 supplies the redaction set, the origin record and the add-back path. Brief 01
  supplies the binaries.
- The CI fixture accepts only the DSN shape
  `postgresql://<user>:<password>@127.0.0.1:<port>/postgres?sslmode=disable`
  (`workflow/internal/pgtest/fixture.go`, `pgtest.Parse`).

Design-fit: D3 (as clarified). The server runs in the run's shared namespace in the witness
Job, one per tagged row, started before the row and torn down before the next row starts,
and no row runs concurrently while it is up. D2: one generated credential per row, valid on
that row's server only, dead at teardown. D5: the fixture role is
`LOGIN CREATEDB CREATEROLE NOSUPERUSER`. `LOGIN` is not a grant: it is what lets the role
connect at all. The D5-ruled grants are exactly `CREATEDB CREATEROLE NOSUPERUSER`. D4=A: the evidence goes in the existing witness
cells.

## Human decision

D2, D3 (with its clarification), D4 and D5 are ruled. The human act at done is acceptance
of the fail-closed table below and the security review. No new option is open.

## Ground rules

- One choke point in statusgen starts, injects and tears down. Nothing else starts a server.
- The lane runs only with `--sandbox container-netns` **and** `--service-lane witness-job`,
  and only after the helper has approved the namespace. It is never inferred from the
  environment.
- Every failure is could-not-check, never pass and never the row's own fail. A row whose
  teardown fails loses its verdict even when its command passed.
- The DSN is set only through brief 02's add-back path, after the scrub, on that row only.

## Task

1. Add `--service-lane witness-job`. Refuse it, before any row runs, without
   `--sandbox container-netns`, without an admission receipt, or with another value.
2. The choke point, per `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN` row: a fresh
   0700 data directory under the row's scratch; `initdb` and `postgres` in a nested user
   namespace mapping one non-zero uid (network namespace shared); listen on `127.0.0.1` and a
   socket directory in the row's scratch at a per-row port; two random passwords (bootstrap
   superuser, fixture role `LOGIN CREATEDB CREATEROLE NOSUPERUSER`); bounded readiness; then
   set the DSN through brief 02's path with origin `generated`, replacing any inherited value.
   Client authentication is a password method (`scram-sha-256`) on both the Unix socket and
   loopback: `initdb -A scram-sha-256` with the bootstrap password read from a file in the
   row's scratch, or explicit `pg_hba.conf` lines to the same effect, and no entry that
   admits a connection without a password. `initdb`'s default admits those connections
   without one, and then D2's "valid only on that row's own server" would not hold.
3. Teardown when the row's process group ends (exit, timeout or signal): `immediate` stop,
   remove the data directory, confirm no server process of the row survives.
4. Serialize: while a service is up no other row starts; the next row starts only after
   teardown is confirmed.
5. Fail closed (could-not-check): no binaries; plain host lane; tagged row without the flag;
   failed `initdb`, start or readiness; refused nested `unshare`; teardown not confirmed;
   redaction set or origin record not built.
6. Witness: the row's Result cell carries `service-lane=witness-job` beside `sandbox=<mode>`;
   the note carries the server version, the run's `Container-Image` digest, the teardown
   result and the origin record.
7. `witness.sh`: add `--service-lane witness-job` to the brief-run `verifyrun` command inside
   `netns_run`. No other caller passes it.
8. Add every mutation below to `verifyrun-netns-mutations.json`.
9. **Doc.** In `docs/verify-row-strength.md`, "What an admitted row can reach" (:307-324),
   add the lane's generated DSN to what the run hands a tagged row itself, only under
   `--service-lane witness-job`. Every other variable is still dropped, so the statement
   `statusgen/verifieradmission.go:214-216` relies on stays true.

## Verify

Rows 1 to 7 run with fake `unshare`, `initdb`, `postgres` and `pg_ctl` on PATH where a real
server is not needed; rows 8 and 9 need the real binaries and runs in the witness Job.


Pre-mortem (threat model):
- The lane runs on the host container lane because the nested `unshare` happened to work.
  Row 2 catches it.
- A server outlives its row and a later row reaches it. Rows 4 and 5 catch it.
- The DSN or a password is written to a record. Row 6 catches it.
- The server listens beyond loopback. Row 8 catches it.
- The server admits a connection without the row's password. Row 9 catches it.
- The lane starts before the namespace is proved. Row 7 catches it.
- A stray non-server process left by a row reaches a later row's server. Accepted residual
  risk (design page, "Same-run readers"): same reach as today's same-uid concession.

The implementation must create the exact named tests. An empty go-test match is not a PASS.

## Evidence

<!-- Independent verifier appends one row per Verify command after implementation. -->

## Review

Security review owes: the flag's refusals, every fail-closed path, the teardown and
survivor check, the serialization, and the redaction of every sink.
