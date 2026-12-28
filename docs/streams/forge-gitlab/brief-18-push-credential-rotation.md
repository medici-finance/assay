---
brief: assay:assay:forge-gitlab:18
title: Rotate the board-push credential in one process — the new value never reaches a shell, a transcript, a log or argv
why: >-
  On GitLab the board regeneration job pushes with a project or group access token held in a
  masked, protected CI/CD variable. Access tokens expire, and when this one did (#2910) the
  job reported a racing default branch five times over instead of an expired credential. Part
  A of #2910, the push-failure classifier, makes that failure name itself. This brief is part B:
  there is no supported way to replace the token. Today a human mints the new value in the
  forge's settings page and pastes it into the variable, or a desk would have to carry it
  through a shell or a transcript. This brief designs one in-process path that rotates the
  token, writes the new value straight into the variable, keeps the variable masked, protected
  and (where chosen) hidden, and proves the new token works and is not about to expire before
  the next regeneration needs it. The value exists only in the forge and in the memory of one
  process.
wave: 5
depends: ["forge-gitlab/15"]
unblocks: []
effort: M
gate: human
decision-issue: 2912
ruling: "https://github.com/medici-finance/assay/issues/2912#issuecomment-6640161913"
design: DR-forge-gitlab-18
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  The brief handles a live push credential to the default branch (sensitive-data: yes). The new
  verb holds a repository-write token in memory and writes it into a CI/CD variable, and the
  credential it runs under can rotate project access tokens and read the project's unhidden
  CI/CD variables. The human confirms the choices in `## Human decision`. These are the
  mechanism; the token level; who holds that rotator credential and whether a desk may run
  the verb; the token lifetime and the minimum remaining lifetime the proof demands; whether
  the variable is made hidden; what counts as proof when the forge refuses
  self-introspection to a repository-only token; and whether the old token is revoked before
  or after the new one is proven. The design-approval record is owed before this brief leaves
  `todo`.
decision-trigger: creation
issues: [2910]
schema: brief-v2
version: 2
id: 22ce73f5-1c40-4fc9-9f58-fcad9624341d
supersedes: []
gates: []
feathers: []
authored: 2026-10-14 by worker-desk authoring session (#2910 part B, design only)
sources:
  - "#2910: the field report. The regen job pushed with an expired board-push token; every attempt answered HTTP Basic access denied, a direct token read answered 401 Token is expired, and the retry loop printed `push rejected: main moved` five times before blaming a fast-moving default branch. The issue asks for two things: a credential check before the push that names expired, revoked, wrong scope, non-fast-forward and other auth failures distinctly (part A, open as #2913 and not yet merged), and a rotation path that keeps the new value inside GitLab, preserves masked and protected, and proves the new token active and unexpired before the next regen (part B, this brief)"
  - "docs/adopting-assay-gitlab.md §2c (Board-push credential — `STATUSGEN_PUSH_TOKEN`): token kind is a project or group access token, never a human PAT and never a §1 role-fleet token; scope `write_repository` only, never `api`; Maintainer (40) under a protected default branch; the variable masked AND protected, because a masked-only variable reaches merge-request pipelines"
  - "docs/adopting-assay-gitlab.md §5 (Token custody rules): rotate-on-mint, at most one valid credential, a short expiry backstop as a human-only setting, owner-only files, path-only printing, never an env variable or argv; §2g: the role-PAT renewal script, bash plus `glab`, which writes each new value to an owner-only file. That pattern does not fit a value whose destination is a CI/CD variable, not a file"
  - "tools/desk/cmd/deskfleet/main.go:1-45 and client.go:37-55, :159-175: the Go-native GitLab provisioning verb. Credentials come from FILES only and are never printed. `GITLAB_API_BASE` has no default host, plain http is accepted for loopback only, and no redirect is followed because a followed redirect would forward `PRIVATE-TOKEN` to whatever host the Location names. fleet_test.go:115 `TestFleetTokenNeverEscapes` is the sentinel pattern this brief reuses; cmd/deskfleet/mutations.json is its muhar spec"
  - "statusgen/init.go:775-793 (`initGitlabCI`): the scaffolded regen job's unset-token refusal and its push. Part A owns any change there; this brief changes nothing in it"
  - "GitLab REST API, as documented by the vendor at authoring and NOT dereferenced offline (choices 5 and 6 are ratified on the vendor's documentation; Verify rows 19 and 20 dereference these on the target instance after implementation): project and group access token list, create, get-by-id, rotate (returns the new value once and revokes the predecessor) and revoke; personal access token self-information (`GET /personal_access_tokens/self`, fields id, active, revoked, expires_at, scopes); project CI/CD variables create, update and get (masked, protected, environment scope; hidden settable only at creation); Git smart-HTTP receive-pack advertisement, which requires write access"
  - "freshness-checked 2026-10-14 @ 9a8df91dc (origin/main): `deskfleet` has subcommands `provision` and `labels` and no push-token path; no non-test file under tools/desk/cmd/deskfleet imports os/exec; no tool in the tree writes `STATUSGEN_PUSH_TOKEN`; windows-port/16 (`deskfleet renew`, role PATs) is `todo`"
exec-tier: strong
exec-tier-why: >-
  Questions (a) and (c). Who holds the rotator credential and what counts as proof are design
  decisions the facts do not settle. The dangerous mistakes all pass a happy-path test: a debug
  line that prints the value, a variable update that silently drops the protected flag, a
  liveness probe sent to a host named in a server response, an install failure that reports
  success, or a proof that reads the old token's record.
domain: complicated
outcome: none
tier: free
consumers:
  - "tools/desk/cmd/deskfleet/main.go: fixed-here (the `push-token` subcommand's usage text and its perf-measured verb entry; the command tree is in cli.go and pushcli.go, the verb in pushrotate.go)"
  - "docs/adopting-assay-gitlab.md: fixed-here (§2c gains the \"Rotating it\" subsection with the procedure, defaults, outcomes and check mode; §5 gains one line saying the board-push credential rotates through `deskfleet push-token`, not the role-PAT path)"
  - "statusgen/init.go: out-of-scope (the regen job's pre-push credential check and its distinct expired, revoked and wrong-scope outcomes are part A of #2910, in its own pull request; this brief adds nothing to the scaffold)"
  - "tools/renew-fleet-gitlab-tokens.sh: out-of-scope (it rotates role PATs, a different credential class; §2c forbids pointing the push variable at a role token)"
  - "docs/streams/windows-port/brief-16-deskfleet-renew-and-the-go-owned-fleet-tables.md: out-of-scope (coordination only: both add a `deskfleet` subcommand and edit its usage text; whichever lands second merges main)"
  - "docs/streams/forge-gitlab/README.md: fixed-here (the tier table, the wave line and the issue map)"
files:
    - tools/desk/cmd/deskfleet/pushtoken.go
    - tools/desk/cmd/deskfleet/pushtoken_test.go
    - tools/desk/cmd/deskfleet/fake_test.go
    - tools/desk/cmd/deskfleet/main.go
    - tools/desk/cmd/deskfleet/mutations.json
    - docs/adopting-assay-gitlab.md
    - changelog/forge-gitlab-18-push-credential-rotation.md
checks:
  - id: "1"
    class: ci
    run: cd tools/desk && go build ./... && go vet ./cmd/deskfleet/ && go test ./cmd/deskfleet/ -count=1 > "${TMPDIR:-/tmp}/b18-r1.out" 2>&1 && grep -E -e '^ok' "${TMPDIR:-/tmp}/b18-r1.out"
    expect:
      - {kind: stdout, op: contains, value: ok}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `ok`, the one line for the deskfleet package
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenNeverEscapes$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r2.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenNeverEscapes'' "${TMPDIR:-/tmp}/b18-r2.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. Three sentinels: the new value, the rotator credential, and the variable''s existing (predecessor) value, planted on an unhidden variable so the fake returns it on every variable read and echoes the new value in the write response. Runs: a full `rotate`; the `rotated-not-installed` run; a variable write answering 400 whose `message` quotes the submitted value; the `contained: revoked` run; the `containment-failed` run. No sentinel appears in stdout, stderr, the report, the process environment, or any file created under the out dir or `TMPDIR` during the run. The fake records the new value in exactly three places: the variable-write body, and the credential of the self and push probe requests, all on the fake''s host. Mutations M1 and M11 turn it red'
  - id: "3"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenSourceGuard$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r3.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenSourceGuard'' "${TMPDIR:-/tmp}/b18-r3.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. A `go/parser` walk: no non-test file in the package imports `os/exec`, and `pushtoken.go` calls none of `os.Setenv`, `os.WriteFile`, `os.Create`, `os.OpenFile`. **Negative path**: the same walker, run over a fixture file that plants each forbidden call, reports every one'
  - id: "4"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenRedacts$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r4.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenRedacts'' "${TMPDIR:-/tmp}/b18-r4.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. The secret type rendered through the verbs `%v`, `%+v`, `%#v`, `%s`, `%q`, through `json.Marshal` and through `encoding.TextMarshaler`, alone and inside a struct, yields `[redacted]` and never the sentinel. Mutation M2 turns it red'
  - id: "5"
    class: ci
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenRefusesInputs$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r5.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenRefusesInputs'' "${TMPDIR:-/tmp}/b18-r5.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. Cases: base unset; non-https non-loopback base; base not ending in `/api/v4`; rotator file mode 0644; rotator file missing; reader file mode 0644 for `check`; `--days 0`; `--days 91`; `--min-days` equal to `--days`. Each exits 5 with zero fake requests. A `--token` flag, `check` given `--rotator-token-file`, and `rotate` given `--reader-token-file` each exit 2. `GITLAB_TOKEN` and `PRIVATE_TOKEN` set to valid-looking sentinels with no credential file still exit 5, and neither sentinel reaches the fake. **Advisory only**: `rotate` with `DESK_LOOP` set and every other input valid exits 5 naming the session marker, with zero requests; this proves the refusal fires, not that an automated session is stopped (Threat model)'
  - id: "6"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenPreflight$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r6.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenPreflight'' "${TMPDIR:-/tmp}/b18-r6.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. **Negative paths**, each with every other precondition met: variable unmasked; variable unprotected; variable scope not `*`; variable missing without `--create`; group-level variable only; no active token by name without `--create`; two active tokens by name; scopes `write_repository` plus `api`; scopes `read_repository`; access level 30; default branch unprotected. Each exits 5 naming the failed check, and the fake records zero rotate, create, variable-write and revoke requests. In every case the variable, where present, is unhidden and holds the predecessor sentinel as its value, and no refusal prints it. A token list answering 500 exits 6, not 5, with zero writes. Mutations M7 and M10 turn it red'
  - id: "7"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenPreservesFlags$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r7.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenPreservesFlags'' "${TMPDIR:-/tmp}/b18-r7.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. The fake implements update-resets-omitted-flags. Every variable write the fake records carries masked true, protected true and scope `*`. A hidden variable stays hidden, its value is never returned, and the run still exits 0 on the self and push probes. With `--create` and the hidden choice on, the create body carries the hidden flag. Mutation M3 turns it red'
  - id: "8"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenReadbackCatches$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r8.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenReadbackCatches'' "${TMPDIR:-/tmp}/b18-r8.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. **Single-control negative test** (read-back and write are in the same process, so this is not a layering proof): the verb sends correct flags, but the fake stores and reports protected false, then masked false, then hidden false on a hidden variable, then a different value. With the revoke and its confirming read healthy, each case exits 1 with `contained: revoked <id>` naming the field, the fake records one revoke of the new token id, and it holds no active token by that name afterwards. **Containment failure**, one fault each on the protected-false case: the revoke answers 500; the fake drops the connection on the revoke; the revoke answers 2xx but the confirming by-id read still shows the token active. Each exits 6, prints `containment-failed: revoke <id> by hand` with the new token''s id, and prints no `contained:` line. Mutations M4, M8 and M9 turn it red'
  - id: "9"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenProvesLiveness$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r9.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenProvesLiveness'' "${TMPDIR:-/tmp}/b18-r9.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. Healthy run: exit 0 and three proof lines, `by-id`, `self` and `push`. **Negative paths**, one fault each: by-id revoked; by-id inactive; by-id scopes widened; by-id expiry 3 days away with `--min-days 7`; by-id expiry 5 days earlier than requested; self id equal to the predecessor''s id; push probe 401; push probe 403. Each exits 1 naming the probe and field, never a value. Mutation M5 turns it red'
  - id: "10"
    class: ci
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenSelfScope$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r10.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenSelfScope'' "${TMPDIR:-/tmp}/b18-r10.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: contains, value: 'self: not-permitted-by-scope'}
    text: 'exit 0, `--- PASS:` printed. A self answer of 403 insufficient scope, with by-id and push healthy, exits 0 and prints `self: not-permitted-by-scope`. A self answer of 401, or 403 with any other message, exits 1'
  - id: "11"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenProbeHostBound$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r11.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenProbeHostBound'' "${TMPDIR:-/tmp}/b18-r11.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. The fake''s project record names a clone URL on a second `httptest` server B. The push probe still goes to the API host: the fake records it, a precondition without which B''s count proves nothing, and B records zero requests. A push probe that the fake answers with a 3xx to B exits 1, and B records zero requests. With a base of `<fake>/prefix/api/v4`, the fake records the push probe at `/prefix/<project path>.git/info/refs`. Every push probe the fake records has no userinfo in its URL and carries its credential in the `Authorization` header. Mutation M6 turns it red'
  - id: "12"
    class: ci
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenInstallFails$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r12.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenInstallFails'' "${TMPDIR:-/tmp}/b18-r12.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. The variable write answers 500 three times: the run exits 1 with `rotated-not-installed` and the re-run instruction, after exactly three write attempts. A second run against the same fake state rotates the active token again, installs, proves and exits 0. **Lost rotate response**: the fake performs the rotate (revokes the predecessor, issues the new token) and then drops the connection before responding. The run exits 1 with `rotate-response-lost`, and a re-run recovers to exit 0. In both cases, at the end the fake holds exactly one active token by that name, and the variable holds the value of that token. **Concurrent run**: the fake answers a rotate of an already-revoked id with 400; the run exits 1 with `rotate-refused`, reporting the status only, and the fake records zero variable writes'
  - id: "13"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenCheckMode$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r13.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenCheckMode'' "${TMPDIR:-/tmp}/b18-r13.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. `check` runs under `--reader-token-file`; the fake records every request under the reader sentinel and none under the rotator sentinel, and zero POST, PUT and DELETE requests. Healthy exits 0; revoked exits 1; zero active tokens by name exits 1 with `no-active-token`; two exits 1 naming the count; a token list answering 500 exits 6. **Out-of-band read, not an independent layer** (it shares the by-id comparator with `rotate`): the fake is seeded directly with a token expiring in 2 days, as if installed without `rotate`''s proof. `check` with `--min-days 7` exits 1 naming `expires_at`. Mutation M5 turns it red'
  - id: "14"
    class: ci
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenDryRun$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r14.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenDryRun'' "${TMPDIR:-/tmp}/b18-r14.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. `rotate --dry-run` names every step of Task 3-5 and the fake records zero requests'
  - id: "15"
    class: ci
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestFleetTokenNeverEscapes$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r15a.out" 2>&1 && grep -F -e ''--- PASS: TestFleetTokenNeverEscapes'' "${TMPDIR:-/tmp}/b18-r15a.out" && go test ./cmd/deskfleet/ -run ''^TestNoAPIHostLiteral$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r15b.out" 2>&1 && grep -F -e ''--- PASS: TestNoAPIHostLiteral'' "${TMPDIR:-/tmp}/b18-r15b.out" && go test ./internal/deskkit/ -run ''^TestNoAmbientEnvTokenRead$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r15c.out" 2>&1 && grep -F -e ''--- PASS: TestNoAmbientEnvTokenRead'' "${TMPDIR:-/tmp}/b18-r15c.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: each `--- PASS:` line printed. The existing escape, host-literal and ambient-token guards stay green
  - id: "16"
    class: host
    run: 'D=167cecb995a11760768ee3d1fa9e01d149accb0c && B=7f61cff94b188d46b4e38e6259798d85bb5d4510 && git cat-file -e "$D^{commit}" && git cat-file -e "$B^{commit}" || exit 3; test "$(git rev-parse "$D^1")" = "$B" && echo "files changed: $(git diff --name-only "$B" "$D" | wc -l | tr -d '' '')" && echo "of these guarded: $(git diff --name-only "$B" "$D" -- statusgen .github ci tools/desk/internal/deskkit/ambienttoken_guard_test.go tools/renew-fleet-gitlab-tokens.sh | wc -l | tr -d '' '')"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^files changed: [1-9][0-9]*$'}
      - {kind: lines, op: contains, value: 'of these guarded: 0'}
      - {kind: exit, op: unknown, value: "3"}
    text: 'Run on the implementing branch before it merges. The `test` fails the row when HEAD is already on main, where the merge-base is HEAD and the diff would print `0` whatever changed. Then prints `0`: no scaffold, workflow or staged-workflow file, no ambient-token ratchet and no role-PAT script changed'
    unmatched:
      - That the pinned commit is the delivery of this brief (reviewer).
  - id: "17"
    class: host
    tags: [mutation]
    run: cd tools/desk && go run ./cmd/muhar -spec cmd/deskfleet/mutations.json
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^Totals: (1[1-9]|[2-9][0-9]|[1-9][0-9]{2,}) caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
    text: Baseline green, control caught, and M1-M11 each `CAUGHT`, with zero `NOT_CAUGHT` and zero could-not-mutate
    unmatched:
      - 'which faults were planted: the run prints the name of each, and the result asks only how many there were'
  - id: "18"
    class: ci
    tags: [dereference]
    run: cd tools/desk && go build -o "${TMPDIR:-/tmp}/b18-deskfleet" ./cmd/deskfleet && cd ../.. && "${TMPDIR:-/tmp}/b18-deskfleet" --help > "${TMPDIR:-/tmp}/b18-r18.out" 2>&1; grep -F -e 'deskfleet push-token rotate' "${TMPDIR:-/tmp}/b18-r18.out" && grep -F -e 'deskfleet push-token rotate' docs/adopting-assay-gitlab.md && grep -F -e 'deskfleet push-token check' docs/adopting-assay-gitlab.md && "${TMPDIR:-/tmp}/b18-deskfleet" push-token rotate --project p --rotator-token-file /nonexistent --token-name t --value x > "${TMPDIR:-/tmp}/b18-r18b.out" 2>&1; test "$?" -eq 2
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The usage line the runbook quotes is the one the built binary prints, both modes are in §2c, and a value-bearing flag is a usage error on the real binary
  - id: "19"
    class: human
    tags: [dereference]
    run: GITLAB_API_BASE="$PT_API_BASE" deskfleet push-token check --project "$PT_PROJECT" --reader-token-file "$PT_READER_FILE" --token-name "$PT_TOKEN_NAME"
    text: |-
      What to look at: Run it before row 20. Pass, all of it: exit 0 or 1; a `by-id` line is printed; no secret value is printed.
      Run by the human after implementation, before row 20. Exit 0 or 1, with a `by-id` line and no value printed. This shows that a read-only reader credential is enough for `check` on that instance. It settles neither choice 5 nor choice 6, because `check` never reads the variable and never calls self-introspection; row 20 re-confirms those
  - id: "20"
    class: human
    tags: [dereference]
    run: GITLAB_API_BASE="$PT_API_BASE" deskfleet push-token rotate --project "$PT_PROJECT" --rotator-token-file "$PT_ROTATOR_FILE" --token-name "$PT_TOKEN_NAME"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Run by the human after implementation, after row 19. , three proof lines (the `self` line passes, or reads `not-permitted-by-scope` under choice 6 A) and a flags line showing masked, protected and the chosen hidden state. The terminal shows no value. These lines re-confirm choices 5 and 6 on the target; if they contradict the ratified answer, the human revises the decision record. **Only if part A (#2913) is merged on main at the time**: the next `statusgen-regen` run on the default branch completes its push with no credential failure from part A''s pre-push check. If it is not merged, the human records that clause as not applicable, and liveness rests on the three probes alone'
  - id: "21"
    class: host
    run: git merge-base --is-ancestor 167cecb995a11760768ee3d1fa9e01d149accb0c HEAD && statusgen --root . --consumers --brief forge-gitlab/18 --delivery 167cecb995a11760768ee3d1fa9e01d149accb0c --base 7f61cff94b188d46b4e38e6259798d85bb5d4510
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: output, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved'}
    text: on the implementing change; the two entries routed `follow-up forge-gitlab/18` are flipped to `fixed-here` there and corroborate against its diff, and the out-of-scope entries carry a reason
  - id: "22"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/deskfleet/ -run ''^TestPushTokenCreatePath$'' -count=1 -v > "${TMPDIR:-/tmp}/b18-r22.out" 2>&1 && grep -F -e ''--- PASS: TestPushTokenCreatePath'' "${TMPDIR:-/tmp}/b18-r22.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. The fake holds the token by name only as expired (inactive), as after #2910. `rotate` without `--create` exits 5 naming zero active tokens and the `--create` re-run, with zero writes. `rotate --create` then sends a create body with the name, scopes exactly `[write_repository]`, level 40 and the requested expiry; it installs, passes all three probes and exits 0, and the fake holds exactly one active token by name. **Containment recovery**: after a `contained: revoked` run, a `--create` re-run against the same fake state exits 0 with exactly one active token'
---

# Brief 18 — Rotate the board-push credential in one process

## Context

The scaffolded GitLab `statusgen-regen` job pushes the regenerated board with
`STATUSGEN_PUSH_TOKEN`. `docs/adopting-assay-gitlab.md` §2c fixes what that credential is: a
project or group access token with `write_repository` only, at Maintainer, held in a CI/CD
variable that is masked AND protected. It also fixes what it is not: a human PAT, or a role-fleet
token minted by `desktoken --forge gitlab <role>`. §5 fixes how this repository treats every
credential it rotates: rotate-on-mint, at most one valid credential, a short expiry, and the
value never in an env variable, argv or output.

Nothing applies §5 to this credential. The role-PAT renewal (§2g, and its Go port
windows-port/16) ends in an owner-only file on the operator's machine. The board-push token
does not belong in a file. It belongs in a forge-side variable that only protected pipelines
receive. So today rotation is a human pasting a fresh value from the forge's settings page
into the variable. A desk asked to help can do no better than carry the value through a shell
or its own transcript. #2910 is what happens when nobody rotates: the token expired and the
regen job misreported it as a race.

This brief designs `deskfleet push-token`. It is one Go process. It reads the rotator
credential from an owner-only file, rotates the access token, and installs the returned value
into the variable over the same TLS connection pool. It then re-reads the variable's flags and
proves the new token is live, with a minimum remaining lifetime. The value never leaves that
process except as the body of the variable write and as the credential of the two liveness
probes, both sent to the configured API host only.

**Relationship to part A.** Part A of #2910 is the push-failure classifier in the regen job.
It is open as #2913 and not yet merged. It is not a brief, and this brief does not depend on it
to be built. The two are designed as independent layers for one property: the token in the
variable works when the regen job needs it. This verb proves liveness at rotation time, from
the operator's side, under the rotator credential and the new token. Once #2913 merges, part A
will check it again at every regen, from inside the job, under the token itself, and will name
an expired or revoked token instead of a racing default branch even if this verb never ran.
**Until #2913 merges, the three proof probes and `check` mode are the only liveness controls,
and `check` shares the probes' by-id comparator, so liveness has no independent layer.** Every
liveness claim below that names part A is contingent on that merge.

files:
- `tools/desk/cmd/deskfleet/pushtoken.go` (new) — the `push-token` subcommand, its `rotate` and `check` modes, the redacting secret type, preflight, install, read-back, containment and proof.
- `tools/desk/cmd/deskfleet/pushtoken_test.go` (new) and `tools/desk/cmd/deskfleet/fake_test.go` — the fake GitLab gains the access-token, variable, self-information and receive-pack routes.
- `tools/desk/cmd/deskfleet/main.go` — usage text and dispatch.
- `tools/desk/cmd/deskfleet/mutations.json` — the named mutations below.
- `docs/adopting-assay-gitlab.md` — §2c rotation procedure; one line in §5.
- `changelog/forge-gitlab-18-push-credential-rotation.md` (planned).

layering: flat tool, one new file in an existing command. The meaningful rules are pure
functions over decoded responses: preflight predicates, the flag comparison and the proof
comparator. The external effects stay in deskfleet's existing `apiClient`. No new package and
no deskkit change, because no other verb needs a CI-variable writer (Task 1, rows 3 and 6).

design-fit:
  owner: tools/desk/cmd/deskfleet (the Go owner of GitLab fleet provisioning, its API client and its credential-file custody)
  contract: none — no semantic-owner row covers CI-variable credential custody; S-identity is about which identity a session resolves to, not how a stored credential is replaced
  retires: ["the by-hand paste of a rotated value into the CI/CD variable (§2c), for rotation and first creation"]
  weight: "verbs +1 (`deskfleet push-token`, two modes); flags +7 (`--project`, `--rotator-token-file`, `--reader-token-file`, `--token-name`, `--days`, `--min-days`, `--create`; `--dry-run` reused); refusals +12 (Task 2, including the advisory session-marker refusal); rule-text lines about +25 in §2c"
  why-add: >-
    It cannot live in the role-PAT renewal script or its port. Those end in an owner-only
    file, and a shell transport would put the value into a variable-update command's argv or
    stdin. It cannot live in the regen job, because writing a CI/CD variable needs `api` scope,
    which §2c forbids for the push token. The removal considered instead is retiring the stored
    credential altogether, letting the job push with its own job token where the instance
    supports that. It is Human decision choice 1, option C, and it would retire this verb. It
    is not the default because instance support and its interaction with protected branches
    are not established.

single-point-of-failure: the verb's in-process handling of the new value, for confidentiality — NONE that detects a leak: forge-side lifetime only bounds the damage (rotation revokes the predecessor at once, and a leaked value dies at the next rotation or at expiry, at most `--days` away), and a second detecting layer is infeasible because outside the forge the plaintext exists only inside this one process, so no other component can see a copy without itself holding the value; the forge's masked and protected flags govern a different exposure path (CI job logs and unprotected pipelines), not the verb's own output. For flag integrity the control is the read-back plus containment, which runs in the same process as the write and is therefore not independent of it. For liveness the control is the three proof probes. The one genuinely independent layer behind them is part A's pre-push credential check, which would run in a different component (the regen job), under a different credential (the token itself), at a different time (every regen); it is contingent on #2913, open and not yet merged at authoring. Until it merges, liveness has NONE behind the probes: `check` mode shares their by-id comparator, so it is not independent.

facts:
- **Credential shape** (§2c, 2026-10-14 @ 9a8df91dc): a project or group access token,
  `write_repository` only, Maintainer (40); the variable masked AND protected. The push token
  cannot call the REST API, and must not be given `api`.
- **Rotator credential**: rotating a project access token and writing a project CI/CD variable
  both need a Maintainer-or-above credential with `api` scope. That credential can also read
  every unhidden variable of the project. Who holds it is Human decision choice 3.
- **deskfleet conventions** (2026-10-14 @ 9a8df91dc, `main.go:1-45`, `client.go`): credentials
  from files only, checked by `deskkit.ClassifyCustodyOwnerOnly`; `GITLAB_API_BASE` required,
  https or loopback http; redirects never followed; `--dry-run` makes zero network calls; exit 0
  ok, 1 a step failed, 2 usage, 5 refused. This brief adds 6 (`deskkit.ExitUnverifiable`) for a
  step that could not be verified: in `check` when a read fails, in `rotate` when a preflight
  read fails (Task 3), and in `rotate` on `containment-failed` (Task 4).
- **Vendor behaviour this design leans on** (documented by the vendor at authoring; dereferenced
  on the target instance after implementation by rows 19 and 20, not offline and not before
  ratification):
  - rotate returns the new value once and revokes the predecessor at once;
  - hidden can be set only when a variable is created, and a hidden variable's value is never
    returned by the API;
  - updating a variable without a flag may reset that flag, so the verb always sends both;
  - the receive-pack advertisement answers 200 only for a credential that may write the
    repository. It does not test protected-branch rights, which are decided per ref update;
  - whether `GET /personal_access_tokens/self` answers a token whose only scope is
    `write_repository` is NOT established. Human decision choice 6 sets what happens if it
    does not.
- **Part A**: a separate pull request on #2910 that adds the regen job's pre-push credential
  check. This brief neither edits nor tests it (Ground rules).

### Threat model

Defended:
- The new value escapes through stdout, stderr, the run report, a log line, the process
  environment, argv, a temp file, or (when a desk runs the verb) the session transcript.
- The variable loses masked, protected or hidden during the update.
- The value is sent to a host other than the configured API host: a response-supplied clone
  URL, a redirect, a cleartext base.
- A token is installed that is revoked, inactive, wrongly scoped or close to expiry, and this
  is found only when the next regen fails.
- A rotation fails halfway: rotated but not installed, rotated with the response lost, or
  installed but with wrong flags.
- Containment itself fails: the revoke of a wrongly installed token errors or does not take,
  and the run reports success anyway.
- A token value that the forge returns in a response (the predecessor's value in the preflight
  read of an unhidden variable, the new value echoed by the variable write or the read-back, or
  a forge error message that quotes the submitted value) reaches the output.
- The verb runs under an ambient credential instead of the named file.

Not defended, accepted as the trust root:
- Whoever holds the rotator credential. A Maintainer with `api` can rotate this token, read
  the project's unhidden variables and push directly. The verb narrows how that power is used
  for this one job; it does not reduce the power. Choice 3 decides who holds it.
- An automated session that runs the verb on purpose or by accident. Any process that runs
  as the same operating-system user as the rotator file's owner can read that file and run the
  verb. The owner-only mode check (`ClassifyCustodyOwnerOnly`) tests the file's mode, not
  which principal is calling. Under Human decision choice 3 A this is held back only by
  operational custody: the rotator file must sit where no automated session's operating-system
  user can read it, for example under a separate account or in a credential store that needs
  an interactive unlock. Task 2's session-marker refusal is advisory only. A session that
  unsets the marker passes it, so it is not counted as a defended layer.
- A compromised machine that can read the verb's process memory. Zeroing the secret's bytes
  at the end of the run is best-effort hygiene, not a control: response buffers and encoder
  copies hold the plaintext too.
- A compromised forge.

Every defended item maps to a Verify row in the pre-mortem table below.

### Risk-files cross-read

The `files:` block sits under `tools/desk/cmd/deskfleet/`, a credential-handling path. The four answers
were read against it, not defaulted:
- **sensitive-data: yes.** The verb holds a repository-write credential in memory, and the
  rotator credential it runs under has `api` scope. `check` runs under a separate read-only
  reader credential.
- **regulatory: no.** No regulated data is involved.
- **customer: no.** The only behaviour that changes is how one CI credential is replaced.
- **irreversible: no.** Rotation revokes the predecessor on purpose. A failed install is
  recovered by running the verb again, and the containment revoke is recovered by `--create`.
  A containment revoke that cannot be confirmed exits 6 with `containment-failed`, and the
  operator revokes that token by hand.
  Nothing outside the token and the variable changes.

## Edition

Minimum GitLab tier: **free** on a self-managed instance. The vendor documents project and group
access tokens on every self-managed tier, and as a paid feature on its hosted service. Rotate
and hidden variables need a recent server version. Neither tier nor version is asserted here
for any instance. Before ratifying, the human reads them off the target's help page, which needs
no credential and no unbuilt verb, and decides choices 5 and 6 on the vendor's documentation
for that version. Row 20 re-confirms both on the target after implementation. If the target
lacks hidden variables, Human decision choice 5 falls back to masked and protected, which is
§2c's floor.

## Human decision

The automation's board job pushes with a repository-write access token kept in a masked,
protected CI/CD variable. These tokens expire. Today the only way to replace one is for a
person to create a new value in the forge's settings page and paste it into the variable, or
for an automated session to carry the value through a shell or its own transcript. The proposal
is one command that rotates the token and writes the new value into the variable inside a
single process. The value is never printed, never placed in a command line, an environment
variable or a file, and never shown to the person or session running the command. The command
keeps the variable masked and protected, and proves the new token is live and not about to
expire. Seven choices need a human answer. Each has a recommended default.

1. **Mechanism.** (A) A new subcommand of the existing Go provisioning tool that calls the
   forge's rotate endpoint and writes the variable in-process. (B) Extend the existing shell
   renewal script: rejected, because it would put the value into a variable-update command's
   arguments or input. (C) Stop storing a credential at all, if the instance can let the job
   push with its own short-lived job token: this would retire the command, but instance support
   and its protected-branch behaviour are not established. **Recommended: A**, with C recorded
   as a later investigation.
2. **Token level.** A project access token (one project) or a group access token (every
   project in the group). **Recommended: project**, the smaller blast radius. The command as
   briefed handles a project token only (Task 1); choosing group means revising Tasks 1 and 3
   before dispatch.
3. **Who holds the rotator credential.** Rotating needs a Maintainer credential with full API
   scope, which can also read the project's unhidden CI/CD variables. (A) A person's own
   credential in an owner-only file, and that person runs the command. (B) A dedicated rotator
   service account whose credential sits in automation custody, so an automated session may
   run it. (C) An existing automation role account: rejected, because no role should gain
   project-variable access as a side effect. **Recommended: A**. B is a later decision once A
   has run cleanly. Under A, the command cannot tell the person from an automated session
   running as the same operating-system user: such a session can read the credential file and
   run the command. A only holds if the file is kept where no automated session's user can
   read it, for example under a separate account or in a credential store that needs an
   interactive unlock. The command's refusal when it sees an automation-session marker is
   advisory only, because a session can unset the marker.
4. **Lifetime and threshold.** **Recommended: 30-day tokens; the command refuses more than 90;
   the proof requires at least 7 days remaining and an expiry no earlier than one day before
   the requested date**; the read-only check mode alarms below 7 days.
5. **Hidden.** Hidden variables can never be read back through the UI or API, but the flag can
   be set only when the variable is created. **Recommended: yes**, by one human-run
   delete-and-recreate through the command's create path where the instance supports it;
   otherwise masked and protected, which is the existing floor.
6. **Proof when self-introspection is refused.** If the forge will not answer the "describe
   this token" endpoint for a repository-only token, (A) accept the rotator-side read of the
   same token record plus a live push-permission probe as proof, and say so in the output; or
   (B) fail the rotation. **Recommended: A**. Any other self-introspection failure still fails.
7. **Order of replacement.** (A) Rotate first: the forge issues the new token and revokes the
   old one in one call, then the command installs and proves the new one. At most one valid
   push credential exists at any moment. But any failure between the rotate and a proven
   install (a crash, a lost response, a failed write, a containment revoke) leaves the board job
   unable to push until someone re-runs the command. (B) Create a second token, install it,
   prove it, then revoke the old one: the old token keeps working through any failure, at the
   cost of two valid credentials for the length of a run, and a crash mid-run leaves an extra
   token that the next run refuses until a person revokes it. **Recommended: A**, matching the
   existing rule that at most one credential is valid. What A gives depends on part A of #2910,
   which is open as #2913 and not yet merged. Once it merges, the board job's own pre-push check
   names the outage if a re-run is forgotten. Until then nothing does: a forgotten re-run shows
   up as the original #2910 misreport, a racing default branch, and is found only by `check` or
   by reading the job log. A human ratifying before #2913 merges accepts that gap under A, or
   picks B.

Options:
1. **Approve as briefed.** All seven recommended defaults. The command is built as designed, and
   a design record is written from this answer.
2. **Approve with changes.** Name the choice and the option. The brief is revised before
   dispatch.
3. **Hold.** The credential keeps being rotated by hand, and its expiry is surfaced only by the
   board job's own failure.

Default if no answer: none — blocks until answered.

## Ground rules

- NEVER git push, trigger workflows, or call a live forge. Every forge interaction in this
  brief's tests is an `httptest` server, and the fake value is a sentinel string.
- Stop at `implemented`. You do not set verified or done. Rows 19 and 20 are human-run.
- Touch nothing under `statusgen/`, `.github/` or `ci/`. The regen job and its pre-push check
  belong to part A of #2910. Do not reimplement, test or wait for them here.
- Add no input path for any credential other than a file named by a flag. No stdin, no argv
  value, no environment variable. `GITLAB_API_BASE` is a URL, not a credential, and stays as
  `deskfleet` reads it today.
- Spawn no subprocess. Do not shell out to `git`, `glab` or `curl`; the receive-pack probe is
  an HTTP request made by the same client.
- Change nothing on the role-PAT paths (`provision`, `labels`, the renewal script,
  `desktoken`). Raise no ratchet ceiling in deskkit.
- If anything is unclear or contradicts repo state, report NEEDS_CONTEXT. Do not guess a vendor
  behaviour: a fake server encodes the documented one, and rows 19 and 20 check it live.

## Task

### 1. The subcommand and its secret type

```
deskfleet push-token rotate --project <path-or-id> --rotator-token-file <file> --token-name <name>
                            [--days N] [--min-days N] [--create] [--dry-run]
deskfleet push-token check  --project <path-or-id> --reader-token-file <file> --token-name <name>
                            [--min-days N]
```

- The verb handles a **project-level** variable and a **project** access token only. A
  group-level variable or group token, which §2c also allows, is out of scope and is refused
  (Task 3).
- `check` takes its own `--reader-token-file`, so a monitor that may run often does not need
  the `api` rotator credential. A credential with read-only API scope at Maintainer is enough
  for the token list and the by-id read. `check` refuses `--rotator-token-file`, and `rotate`
  refuses `--reader-token-file`.

- The variable key is the constant `STATUSGEN_PUSH_TOKEN`, not a flag, so the verb cannot be
  pointed at another variable.
- The returned value is decoded straight into a dedicated unexported type. Its `String`,
  `GoString`, `Format`, `MarshalJSON` and `MarshalText` all render `[redacted]`. The only way to
  read the bytes is one unexported method, which feeds three consumers: the variable-write body
  encoder, the probe requests' credential, and the read-back's constant-time compare. Zeroing
  the byte slice at the end of the run is best-effort hygiene, not a control (Threat model).
- **Every response that can carry a token value decodes into a type with no plaintext field.**
  That covers the variable reads (preflight and read-back), the variable write's response, and
  the rotate and create responses. The variable type's `value` field is the redacting type,
  never a `string`. The preflight never reads the predecessor's value at all. The read-back
  reads it only for the compare. For these endpoints a non-2xx response is reported by HTTP
  status alone. The forge's `message` or `error` body is never printed, because a forge error
  can quote the value that was submitted. This extends deskfleet's existing rule that a
  token-minting response never goes through `forgeMessage` to the variable write, the variable
  reads, and rotate.
- `pushtoken.go` calls no `os.Setenv`, `os.WriteFile`, `os.Create` or `os.OpenFile`, and no
  non-test file of the package imports `os/exec`. Row 3 guards this.

### 2. Refusals before any network contact (exit 5, zero requests)

`GITLAB_API_BASE` unset, not absolute, not https outside loopback, or not ending in `/api/v4`
(Task 5 derives the probe URL from it). The credential file is
not owner-only, or is missing. `--days` is outside 1..90. `--min-days` is not below `--days`. A
`--token` or `--value` style flag, or the wrong mode's credential flag, is a usage error (exit
2), because the flag set has none. The ambient variables `GITLAB_TOKEN` and `PRIVATE_TOKEN` are
never read: setting them changes nothing.

**Advisory, not a control:** `rotate` also refuses when the environment carries the desk
loop's session marker (`DESK_LOOP` set and non-empty), naming it. This catches an automated
session that runs the verb without meaning to. It does not stop one that means to, because the
marker is self-declared. The Threat model and Human decision choice 3 say so.

### 3. `rotate`: preflight reads, under the rotator credential

All of these come before any write. A precondition that does not hold exits 5 (refused). A
read that fails in transport or answers 5xx exits 6 (could-not-check), as in `check`. Either
way there are zero writes.
- **The variable.** Read the project-level variable into the no-plaintext type of Task 1. The
  predecessor's value, if the forge returns one, is never read or formatted. The variable must
  exist with environment scope `*`, masked true and protected true. The `hidden` state is
  recorded to be preserved. If the variable is missing, refuse unless `--create`. A group-level
  variable of the same key does not count: the check is on the project-level variable. A refusal
  message names the failed field, never the decoded response.
- **The token.** List the project's active access tokens. Exactly one must carry
  `--token-name`, with scopes exactly `[write_repository]` and access level 40. Zero is refused
  unless `--create`. An expired token is no longer active, so after an expiry, which is the
  #2910 case, preflight finds zero, and the refusal says to re-run with `--create`. Two or more
  are refused, with a message saying the forge holds more than one valid push credential and
  the extras should be revoked by hand.
- **The branch.** The project's default branch must be protected. Otherwise a protected
  variable never reaches the regen job.

### 4. `rotate`: rotate (or create), install, read back, contain

1. Rotate the token with `expires_at` = today + `--days`. With `--create` and no active token,
   create one instead: name, `[write_repository]`, level 40, the same expiry. Keep the new
   token's id. The value lives only in the secret type. If the connection drops or the
   response is unreadable after the rotate was sent, exit 1 with `rotate-response-lost`. The
   report says the predecessor may already be revoked and the new value is unrecoverable, and
   that re-running `rotate` is the recovery: the re-run finds the one active token by name,
   which is the new one, rotates it again, and installs that value (Human decision choice 7).
   If the forge refuses the rotate with a 4xx, for example because a concurrent run already
   rotated (and so revoked) that id, exit 1 with `rotate-refused`, reporting the HTTP status
   only. No variable write follows, and the other run's install stands; `check` confirms it.
   A regen pipeline already running when the predecessor is revoked fails its push, and its
   next run receives the new value.
2. Update the variable with value, `masked: true`, `protected: true` and scope `*` sent
   explicitly on every write. When creating the variable with `--create`, also send
   `masked_and_hidden: true` if Human decision choice 5 is yes and the instance supports it.
   Retry a transport error or 5xx at most twice. A 4xx is not retried. On final failure, exit
   1 with `rotated-not-installed`, reporting the HTTP status only (Task 1). The report says the variable still holds the revoked predecessor
   and that re-running `rotate` is the recovery, because the new token is active and is found
   by name.
3. **Read back.** Re-read the variable. It must show masked true, protected true, scope `*` and
   the recorded hidden state. If a value is returned (an unhidden variable), compare it to the
   secret in constant time without printing either. **Containment**: on any read-back
   mismatch, revoke the new token by id at once, then **confirm** the revoke with a by-id read
   under the rotator credential. The read must show revoked true or active false, or answer
   404. Only then does the run exit 1 with `contained: revoked <id>`, naming the field that
   disagreed. The variable then holds a dead value, and recovery is fixing the flags and
   re-running with `--create`.
4. **Containment failure.** The revoke can answer non-2xx or fail in transport, or the
   confirming read can fail or still show the token active. Then the run exits 6
   (`deskkit.ExitUnverifiable`, because the token's death could not be positively verified)
   and prints `containment-failed: revoke <id> by hand`. It also names the field that
   disagreed. It never prints `contained:`. The variable may now hold a **live** token with
   wrong flags, so this line is the operator's action item. Exit 6 keeps it distinct from
   `contained: revoked` (exit 1).

### 5. `rotate` and `check`: the proof

`rotate` exits 0 only if all three probes pass. Each prints one line with the probe name and
the fields it compared, never a value:
- **by-id**, under the rotator credential, reading the new token's record: active true, revoked
  false, scopes exactly `[write_repository]`, `expires_at` no earlier than the requested date
  minus one day, and at least `--min-days` away.
- **self**, under the new token, `GET /personal_access_tokens/self`: the same fields, and its id
  equals the new id, so the proof cannot pass on the predecessor's record. A 403 naming
  insufficient scope prints `self: not-permitted-by-scope` and counts as passed only under
  Human decision choice 6 A. Any other failure fails the run.
- **push**, under the new token, `GET <web root>/<project path>.git/info/refs?service=git-receive-pack`:
  it must answer 200. The web root is `GITLAB_API_BASE` with its trailing `/api/v4` removed, so
  the scheme, host and any path prefix the instance is served under are kept. The base must
  end in `/api/v4`; otherwise the run refuses before any request. The credential goes in an
  HTTP Basic `Authorization` header, never in URL userinfo. A clone URL from any response is
  never used. A 3xx is a failure.

`check` makes reads only: no POST, PUT or DELETE. Under the reader credential, it finds the
token by name and runs the by-id probe against `--min-days`. Exit 0 healthy, 1 below threshold, revoked, inactive or wrongly
scoped, 6 when a read fails. It is the out-of-band monitor between rotations. It shares the
by-id comparator with `rotate`, so against a comparator defect it is not independent. Part A
would be the independent layer once #2913 merges; until then there is none. Zero active
tokens by name exits 1 with `no-active-token`. Two or more exits 1 naming the count, as the
preflight does.

### 6. Report, docs, mutations

- The report, on stdout, has one line per step: project, variable key, flags, token name, new
  token id, new `expires_at`, outcome. No value is in it.
- Every network mode prints its target before its first request, as `deskfleet` already does.
- `--dry-run` enumerates the steps with zero requests.
- `docs/adopting-assay-gitlab.md` §2c: a "Rotating it" subsection with the procedure, the
  chosen defaults from the Human decision, the containment, containment-failed and recovery
  outcomes, and the `check` mode with its reader credential. It also says that a regen pipeline
  already running during a rotation fails its push and recovers on its next run, and that a
  second concurrent `rotate` ends `rotate-refused`. The subsection says the verb
  handles a project-level variable and a project access token only; a group-level variable,
  which §2c also allows, is out of this verb's scope and is rotated by hand. §5: one line saying this credential rotates through `deskfleet push-token`, not
  the role-PAT path.
- `cmd/deskfleet/mutations.json`: add M1-M11 below. The existing control stays.

## Verify (executable — no prose-only DoD items)

Classes follow the stream convention: `check:ci` runs in CI, `check` is local, `gate:human` is
run by the human against the target instance after the decision and after implementation. `+flow` exercises
verb → client → fake forge end to end. `+mutation` names the muhar mutation that turns it red.
`+dereference` checks a claim against the system it names. Every negative row satisfies every
layer except the one under test, and asserts the specific step or field name in the output, so
it cannot pass on another layer's refusal. Every planted fake value is a sentinel string that
the row also greps for in all captured output.

Test names are this brief's planned deliverables, all under `tools/desk/cmd/deskfleet`:
`TestPushTokenNeverEscapes` (planned),
`TestPushTokenSourceGuard` (planned),
`TestPushTokenRedacts` (planned),
`TestPushTokenRefusesInputs` (planned),
`TestPushTokenPreflight` (planned),
`TestPushTokenPreservesFlags` (planned),
`TestPushTokenReadbackCatches` (planned),
`TestPushTokenProvesLiveness` (planned),
`TestPushTokenSelfScope` (planned),
`TestPushTokenProbeHostBound` (planned),
`TestPushTokenInstallFails` (planned),
`TestPushTokenCheckMode` (planned),
`TestPushTokenDryRun` (planned),
`TestPushTokenCreatePath` (planned).


## Named mutations

Each one goes into `cmd/deskfleet/mutations.json`.
- **M1**, row 2: a debug line prints the secret's raw bytes after rotate.
- **M2**, row 4: `String` on the secret type returns the raw value.
- **M3**, row 7: the variable-write body omits `protected`. Against the reset-on-omit fake, the
  read-back would also catch it; row 7 asserts the request body itself.
- **M4**, row 8: the read-back flag comparison is deleted.
- **M5**, rows 9 and 13: the `--min-days` comparison in the shared by-id comparator is deleted.
- **M6**, row 11: the push probe URL is taken from the project record's clone URL.
- **M7**, row 6: the preflight scope check accepts a scope list that contains
  `write_repository`, instead of one that equals it.
- **M8**, row 8: the containment revoke is deleted, so a mismatched read-back exits 1 and leaves
  the new token active.
- **M9**, row 8: containment prints `contained: revoked` and exits 1 without checking the revoke
  response or making the confirming read.
- **M10**, row 6: the variable type's value field becomes a plain `string`, and a preflight
  refusal formats the decoded variable with `%+v`.
- **M11**, row 2: the variable-write error path appends the forge's `message` to its error line.

## Pre-mortem → detection map

*"This shipped and was wrong. What went wrong?"*

| Failure mode of the work | Caught by |
|---|---|
| The new value is printed by a debug line, an error wrap or the report | rows 2, 4; M1, M2 |
| The value reaches argv, the environment, a temp file or a subprocess | rows 2, 3; Ground rules |
| A desk transcript shows the value because the desk ran the verb | row 2 (stdout and stderr are the transcript); row 20 live |
| A live predecessor value, or the new value, is printed from a variable response | rows 2, 6; M10 |
| A forge error body quotes the submitted value and the verb prints it | row 2, M11 |
| The variable loses protected or masked because an update omitted it | row 7, M3 |
| The forge stores different flags than were sent, and the verb reports success | row 8, M4; containment revokes the token, M8 |
| The containment revoke fails, and the verb reports the token contained | row 8, M9 (`containment-failed`, exit 6) |
| Hidden is lost on update | rows 7, 8 |
| The value is sent to a host named in a response or a redirect | row 11, M6 |
| The probe drops the instance's path prefix, or puts the credential in the URL | row 11 |
| A cleartext base sends the rotator credential or the value in the clear | row 5 |
| An ambient token is used instead of the rotator file | rows 5, 15 |
| `check` needs the `api` rotator credential, widening its exposure | rows 5, 13 (reader credential only) |
| A widened or wrong token is rotated and installed | row 6, M7 |
| The installed token is revoked, inactive or close to expiry, and nobody knows until the regen | row 9, M5; row 13 out of band (shares the comparator); part A in the job only once #2913 merges |
| The proof reads the predecessor's record and passes | row 9 (self id must equal the new id) |
| Self-introspection is refused for a repository-only token, so every rotation fails | row 10; Human decision choice 6, ratified on vendor documentation; row 20 live after implementation |
| Rotated but the install failed, and the verb reports success or loses the token | row 12 |
| The forge rotated but the response was lost, leaving the job without a working value | row 12 (`rotate-response-lost`, re-run recovers to one active token) |
| Rotation silently runs during `--dry-run` | row 14 |
| The `--create` recovery, after an expiry or a containment, is broken | row 22 |
| Two `rotate` runs race, or a regen is mid-push during a rotation | row 12 (`rotate-refused`); the in-flight regen recovers on its next run (Task 4) |
| The implementation edits the regen job or weakens a guard | rows 15, 16 |
| The runbook quotes a usage line the binary does not have | row 18 |
| A consumer of the change is left unrouted | row 21 |
| The vendor behaviour the fake encodes is wrong on the target instance | rows 19, 20 (human, live); **no CI row**, because offline tests cannot prove vendor behaviour |
| The rotator credential holder misuses it | **no row**: accepted trust root (Threat model; Human decision choice 3) |
| An automated session under the operator's account runs `rotate` with the operator's rotator file | **no row**: not defended; choice 3 A relies on operational custody (Threat model; Human decision choice 3). Row 5 tests only the advisory session-marker refusal |
| Part A's pre-push check misclassifies an expired token | **no row here**: part A's own pull request (#2913, open and not yet merged) carries its tests; this brief does not re-test another change |

## Dispatch checklist

```
[x] 1. Rows discriminate: rows 8, 9, 11 and 13 fake a forge that misbehaves after the verb acts correctly, so a confident wrong verb goes red.
[x] 2. Facts dated: repo facts @ 9a8df91dc on 2026-10-14; vendor facts marked undereferenced; choices 5 and 6 are ratified on vendor documentation, and rows 19 and 20 dereference the facts after implementation.
[x] 3. Self-contained: endpoints, flags, exit codes, refusals and probe rules are all in Task.
[x] 4. Risk answers match files: a credential path; sensitive-data yes, the rest read and recorded no.
[x] 5. gate-why names the rotator credential's power and the seven choices.
[x] 6. Effort M, exec-tier strong (a, c).
[x] 7. No shared value changes; consumers names the scaffold as part A's.
[x] 8. design-fit answered; why-add names the retire-the-credential alternative.
[x] 9. Pre-mortem run; three review-only rows carry their reason.
```

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

Verification-Attestation: medici-finance/assay#5778 run=fa08700c1bf72f06ec9daa3f4d56e180a549b2fc2bd2036db21547ff7876afc9 source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f brief=docs/streams/forge-gitlab/brief-18-push-credential-rotation.md model=claude-opus-5-5 tier=strong

### Re-verification 2026-11-08 (desk tools v1.0.78)

The verifier is claude-opus-5-5, a non-implementer at tier strong. It ran at merged main source 2e1ddcbd72c2 under attestation medici-finance/assay#5778, run fa08700c1bf7. Host statusgen and deskdispatch were v1.0.78 on darwin-arm64, with KUBECONFIG=/dev/null, the normal HOME and no forge identity exported. The delivering change is medici-finance/assay#5463, merged as 167cecb995a1. The fail-first base, 7f61cff94b18, is that merge's first parent. The Verify section is byte-identical at base and at head.

**Rows run.** The witness above covers rows 16, 17 and 21, the three `check` rows. They ran on the host with `statusgen verifyrun --rows 16,17,21 --fail-first --base 7f61cff94b18 --timeout 45m`. The timeout is longer than the default because row 17 runs the whole mutation spec. `statusgen verifyrun --check` reports 2 pass, 1 fail and 19 not run, out of 22 rows.

**Rows not run.**
- Rows 1-15, 18 and 22 (`check:ci`) were not run. On darwin these rows run with the network off inside the pinned verify-runner container: v1.0.75, linux/arm64 manifest sha256:576cb2e49407. A dependency probe in that image (`go list -deps -test`, network none, tree mounted read-only) could not resolve modules that these rows build:
  - `github.com/mattn/go-isatty` v0.0.24, for `./cmd/deskfleet` and `./cmd/muhar`;
  - `github.com/jackc/pgx/v5` v5.12.0 and `github.com/pressly/goose/v3` v3.29.0, for `./internal/deskkit` (row 15).

  This is the known module gap in the runner image, medici-finance/assay#4683. These rows are not counted as failed.
- Rows 19 and 20 (`gate:human`) were not run. Each runs `deskfleet push-token` against a live GitLab instance with the human's `PT_*` inputs, and the brief assigns both rows to the human after implementation.

**Fail-first.** The risk line answers sensitive-data: yes, so every row is risk-bearing.
- Row 16 was red at base and fails at head. The row's own Expect says to run it on the implementing branch before merge. On merged main the merge-base equals HEAD, so the leading `test` exits 1 and the row cannot pass after merge. This run gives no evidence either way on the scope obligation itself: no change under statusgen, .github or ci, and none to the ambient-token ratchet or the role-PAT script.
- Row 17 does not discriminate: exit 0 at base and at head. The delivering merge adds the M1-M11 entries to `tools/desk/cmd/deskfleet/mutations.json` (186 added lines). `muhar` exits 0 whenever the run is healthy (baseline green, positive control caught); per-mutation `NOT_CAUGHT` and `COULD_NOT_MUTATE` verdicts do not change its exit code. The row's exit code therefore does not depend on per-mutation verdicts, so it passes with or without the change. Exit 0 at head shows only a healthy harness: the M1-M11 verdicts were not asserted, so the row's Expect (each `CAUGHT`, zero `NOT_CAUGHT`, zero could-not-mutate) is not shown by this run.
- Row 21 does not discriminate: `statusgen --root . --consumers` exits 0 at base and at head.

Rows 17 and 21 are risk-bearing and do not discriminate. Row 16 cannot pass on merged main. These are defects in the Verify definition; no defect in the code was observed. The fix is a Verify-row amendment, for example:
- re-point row 16 at the delivering change's own base and head;
- give row 17 an assertion that each of M1-M11 is reported `CAUGHT`, which the base spec cannot produce;
- give row 21 an assertion that the two `follow-up forge-gitlab/18` entries read `fixed-here`.

**Risk-bearing values.** I enumerated the literal bounds, scopes and flags in `tools/desk/cmd/deskfleet/pushrotate.go` and `tables.go` that the change introduces, ranked them by irreversibility, and derived the top entries from DR-forge-gitlab-18.
- RISK-VALUE: DERIVED — pushRotateMaxDays = 90 @ tools/desk/cmd/deskfleet/pushrotate.go:46 — DR choice 4, "at most 90". It caps the life of a leaked token, and `--days` and `--min-days` outside 1-90 are refused (pushrotate.go:257, :260).
- RISK-VALUE: DERIVED — pushTokenScope = "write_repository" @ tools/desk/cmd/deskfleet/tables.go:70 — DR choice 2, "scopes exactly [write_repository]": the narrowest scope that still lets the board job push.
- RISK-VALUE: DERIVED — pushTokenAccessLevel = 40 @ tools/desk/cmd/deskfleet/tables.go:71 — DR choice 2, Maintainer (40), the level the ruling names for pushing to the protected default branch.
- RISK-VALUE: DERIVED — pushDefaultMinDays = 7 @ tools/desk/cmd/deskfleet/pushrotate.go:47 — DR choice 4, "at least 7 days left". `left < minDays` fails the by-id proof (pushrotate.go:742).
- RISK-VALUE: DERIVED — pushRotateDefaultDays = 30 @ tools/desk/cmd/deskfleet/pushrotate.go:45 — DR choice 4, "30-day tokens by default".
- RISK-VALUE: DERIVED — expiry floor = want.AddDate(0, 0, -1) @ tools/desk/cmd/deskfleet/pushrotate.go:738 — DR choice 4, "an expiry no earlier than one day before the requested date". The same line also refuses an expiry more than one day after the requested date, `exp.After(want.AddDate(0, 0, 1))`. That is stricter than the ruling, in the safe direction.
- RISK-VALUE: DERIVED — write body "masked": true, "protected": true, "environment_scope": "*" @ tools/desk/cmd/deskfleet/pushrotate.go:588 — rows 6 and 7: the forge's update resets any flag it omits, so every write restates the three flags preflight requires.
- Ranked last, reversible knobs that need no derivation: pushRetries = 2 @ pushrotate.go:48, pushListPerPage = 100 @ :49, pushListMaxPages = 50 @ :50.

**Attempts.** There was one attempt (attempt 1, credited): host rows 16, 17 and 21, from 2026-11-08T04:42:23Z to 04:54:01Z. No container attempt was made, because the dependency probe showed the module gap first.

**VERIFY: FAIL**

## Review

Gate: human (from frontmatter; sensitive-data: yes). The Human decision is ratified before
dispatch. A design-approval record, `design: DR-<slug>`, written from that ratification, is added
to this brief's frontmatter before it can move to in-progress. The brief carries no `design:`
key at authoring because no human has decided yet.

A reviewer of this credential-handling design answers both questions in the verdict:
1. What single control stands between a fault and the damage, and is it acceptable? Expected
   answer, per property, matching the single-point-of-failure line:
   - **Confidentiality**: the verb's in-process handling of the value. No layer behind it
     detects a leak. The token's short lifetime and revoke-on-next-rotate only bound the
     damage, to at most `--days`. Acceptable for a short-lived, `write_repository`-only,
     project-level token, with the reasons a detecting layer is infeasible as stated.
   - **Flag integrity**: the read-back with containment. It runs in the same process as the
     write, so it is not independent of it.
   - **Liveness**: the three probes. Part A's in-job pre-push check becomes the one genuinely
     independent layer behind them only once #2913 merges. Until then liveness has none,
     because `check` shares the probes' comparator.
2. Does any Verify row prove a lower layer catches the fault with the upper layer bypassed?
   Expected answer: **no row in this brief does.** Rows 8, 11 and 13 are single-control
   negative tests. Row 8's read-back runs in the same process as the write. Row 11 tests one
   control. Row 13's `check` shares the by-id comparator with `rotate`. The only genuinely
   independent layer is part A's in-job check. It is tested in part A's own pull request
   (#2913, open and not yet merged at authoring), not here, and on main nothing proves that
   layer until it merges.

The reviewer also confirms from the diff that nothing under `statusgen/`, `.github/` or `ci/`
changed, and that no credential input other than `--rotator-token-file` and `check`'s `--reader-token-file`
exists.
