---
brief: assay:assay:windows-port:08
title: Go-native GitLab fleet provisioning — retire the bash+curl+jq script's Windows dependency
why: >-
  A Windows adopter on GitLab cannot complete an install in native PowerShell today, and the
  adoption docs say so outright: "The script itself is **bash + curl + jq**. On native Windows run
  it from Git-Bash or WSL, not from PowerShell" (`docs/adopting-assay-gitlab.md:200-201`), echoed in
  the Windows prerequisites (`docs/adopting-assay.md:904-906`). That is a 1167-line shell script
  standing between a Windows adopter and a working desk fleet — the single largest remaining reason
  the Windows path is not three commands. The same gap has a GitHub-side twin: the `create-labels`
  PRIMITIVE is nine hand-run `gh label create` invocations
  (`docs/adopting-assay.md:738-753`) with no forge-neutral equivalent, so a GitLab adopter's labels
  live only inside that bash script. Porting the provisioning to the Go desk-tools — which
  `windows-port/00` already made cross-compile for Windows — removes the Git-Bash prerequisite and
  puts the credential files under the same owner-only ACL custody the rest of the toolchain
  already enforces on Windows.
wave: 1
depends: ["windows-port/00", "windows-port/02"]
unblocks: ["windows-port/09", "windows-port/16"]
effort: L
gate: human
gate-why: >-
  This brief MINTS AND WRITES LIVE CREDENTIALS: seven GitLab personal access tokens for seven
  service accounts, persisted to disk as `gitlab-<role>.token` files that every desk verb then
  reads. `sensitive-data: yes` follows directly — a custody defect here does not fail a test, it
  leaks a live `api`/`write_repository` token for an entire fleet. What the human is confirming,
  specifically: (1) the PAT custody model on Windows — the `## Human decision` fork below, which
  fixes what "0600-equivalent" means on NTFS for every future Windows adopter; (2) that the
  credential never reaches a process argument, an environment variable, a log line, or an error
  message — only a path is ever printed; (3) that a partial provisioning run REFUSES and reports
  rather than leaving half a fleet with live tokens nobody is tracking. None of the three is a
  correctness property a model can sign off on its own evidence.
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
decision-trigger: creation
design: DR-windows-port-08
decision-issue: 892
issues: []
schema: brief-v2
authored: 2026-09-11 by windows-port authoring session (driver ask, 2026-09-11)
sources:
  - "driver's ask (2026-09-11): a Go-native desk verb replacing tools/create-fleet-gitlab.sh so no Git-Bash/WSL is needed on Windows — role service accounts + PATs, gitlab-<role>.token files with an owner-only Windows ACL, GITLAB_API_BASE recorded, plus a forge-neutral create-labels path for GitLab; dry-run first, refuse on partial state"
  - "docs/adopting-assay-gitlab.md:200-201 — 'The script itself is bash + curl + jq. On native Windows run it from Git-Bash or WSL, not from PowerShell.'"
  - "docs/adopting-assay.md:904-906 — the Windows prerequisites list Git-Bash/WSL for GitLab fleet provisioning explicitly: 'Native PowerShell cannot run it.'"
  - "tools/create-fleet-gitlab.sh:1-60 — the script's own header: seven service accounts, memberships, PATs, avatars, protected branch, approvals, protected tags, merge gates, labels; the REST v4 endpoint list is enumerated once at lines 37-55"
  - "tools/fleet-gitlab-roles.sh:25-33 (ROLE_TABLE) — the seven roles and their access levels/scopes: reviewer/worker/verifier/desk (developer:30), issue-loop/intake-loop (reporter:20), board-writer (developer:30); scopes api or api,write_repository; tools/create-fleet-gitlab.sh:79-84 sources this shared file"
  - "tools/create-fleet-gitlab.sh:746-750 — the custody write today: `( umask 077; printf '%s' \"$token\" > \"$token_file\" )` then `chmod 0600`, then a path-only echo ('path printed, value never echoed')"
  - "tools/create-fleet-gitlab.sh:311,333,403 — the token is passed to curl through a 0600 `curl -K` config file minted under `umask 077`, NEVER on the command line or in the environment"
  - "tools/create-fleet-gitlab.sh:67-68,205,270-272 — the --dry-run contract: 'NEVER hits live infrastructure unless invoked without --dry-run and with GITLAB_TOKEN set; --dry-run makes zero network calls'"
  - "tools/create-fleet-gitlab.sh:14-20 — the tier-safety property to preserve: the protected-branch step never leaves `main` unprotected across a failure, and every settings step runs even when an earlier one fails, with failures collected and reported before a non-zero exit"
  - "tools/desk/internal/deskkit/custodyowner_windows.go:19-25 — the Windows ACL custody pattern this brief must reuse: windowsFileACLModel(path) then evaluateCustodyACL, NOT a mode-bit check"
  - "tools/desk/internal/deskkit/custodyacl.go:1-28 — why: 'os.FileMode's permission bits are synthetic on Windows — a normal file reads 0666 — so the unix 0600 test rejects a token file that is correctly locked by an owner-only ACL (#667)'; a could-not-determine input REFUSES rather than passing"
  - "tools/desk/internal/deskkit/custodyowner_unix.go — the POSIX half behind the same boundary, so a port keeps one guarantee with two implementations rather than two guarantees"
  - "docs/adopting-assay-gitlab.md:176-198 — the token-file NAMING mismatch the port should close: the script writes `<prefix>-<role>-bot.token`, `desktoken --forge gitlab <role>` reads `gitlab-<role>.token`, and today the adopter links or copies them by hand (Windows: copies, 'no ln -s required')"
  - "docs/adopting-assay-gitlab.md:203-231 — GITLAB_API_BASE: required, no fallback, a plain environment variable read via os.Getenv at call time, and explicitly NOT a roster.env key (roster.env only recognises the ASSAY_* allowlist and fails closed on an unrecognised key in that namespace)"
  - "docs/adopting-assay.md:702-755 (PRIMITIVE: create-labels) — the GitHub-only label primitive: nine `gh label create` calls for review-request, six raised-by:<role> stamps, and the authorization-needed/approval-needed PR-state pair"
  - "tools/create-fleet-gitlab.sh:143 (LABEL_TABLE) and :1104-1114 — the GitLab label creation that exists ONLY inside this script, via POST /projects/:id/labels, project-scoped and only inside the --project block"
  - "docs/streams/windows-port/portability-audit.md:38 — the audit's only mention of create-fleet-gitlab.sh is the `/tmp` row; it was never triaged as an adopter-facing needs-port surface, which is the gap this brief closes"
  - "freshness-checked 2026-09-11 @ 35316469 (origin/main): tools/create-fleet-gitlab.sh is 1167 lines of bash; no Go desk verb provisions a GitLab fleet; `ls tools/desk/cmd/` shows no fleet/labels command"
consumers:
  - "tools/desk/cmd/deskfleet/: fixed-here (the new verb: `deskfleet provision` and `deskfleet labels`)"
  - "tools/desk/internal/deskkit/custodyacl.go: out-of-scope (this brief CALLS the existing owner-only ACL evaluation; changing the custody decision itself is a different, security-gated change)"
  - "tools/create-fleet-gitlab.sh: out-of-scope (the bash script stays as the reference implementation and the Unix path until the Go verb has run a real provisioning; retiring it is a separate decision, not this brief's)"
  - "docs/adopting-assay-gitlab.md: follow-up windows-port/09 (the doc collapse owns replacing the Git-Bash/WSL prerequisite with the verb)"
  - "docs/adopting-assay.md: follow-up windows-port/09 (the Windows prerequisites list and the create-labels PRIMITIVE's forge-neutral note)"
  - "plugins/assay/skills/install/SKILL.md: follow-up windows-port/09 (§Scope's acquisition-only wording is 09's edit)"
exec-tier: strong
exec-tier-why: >-
  Questions (a) and (c). (a): the custody model on Windows is a design decision the facts do not
  pre-specify — it is the `## Human decision` fork. (c): this is credential-handling code where a
  subtle error survives the brief's own tests — a token that reaches an argv, an environment
  variable, a debug log, or a file whose DACL was never tightened all produce a green run and a
  leaked fleet credential.
version: 1
id: e3b5f1aa-b73a-40e7-b011-179b99ea51cf
files:
    - tools/desk/cmd/
holds:
    - id: Q1
      ask: Have you run the live setup against a real GitLab group yourself, dry run first? No agent can, and no run is on record.
      why: 'live provisioning against a real GitLab group, dry run first | human, in their own identity | could-not-check. BLOCKED for any agent: this row needs a live GitLab group and live credentials. It is the human gate''s own row'
      state: could-not-check
      on-card: true
      typed: true
    - id: Q2
      ask: May a fleet access token be made to last up to 365 days, when the specified lifetime is 7?
      why: patExpiryDays upper bound = 365 @ tools/desk/cmd/deskfleet/provision.go:88 — the bash reference has no upper bound, and nothing in the repo derives this one. It probably mirrors the forge's own maximum PAT lifetime, but that is a claim about an external system that cannot be checked offline. It also leaves open whether a 365-day fleet credential should be possible at all when the spec's lifetime is 7 days.
      state: open
      on-card: true
    - id: Q3
      ask: The Windows code that protects the token files has never run on Windows. Do you accept sign-off without that?
      why: 'The Windows halves are compiled but never executed. custody_windows.go (the protected-DACL create) and tools/desk/internal/deskkit/custodyverdict_windows.go (the Windows read-back classifier) are compiled by row 2, but no runnable row executes them on this host. Rows 7 and 8 exercise the unix halves. Row 17 as written does not require a Windows host, so the human gate could pass without ever observing the Windows create. Recommendation for the human gate: run row 17 on a Windows host, or have a Windows CI leg run the custody tests.'
      state: open
      on-card: true
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./cmd/deskfleet/ && go vet ./cmd/deskfleet/
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: cd tools/desk && GOOS=windows GOARCH=amd64 go build ./cmd/deskfleet/
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '**It cross-compiles for Windows** (the whole point of the port):'
  - id: "3"
    class: host
    tags: [mutation]
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestFleetDryRunMakesNoNetworkCalls' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: — **--dry-run makes ZERO network calls**; the test injects an HTTP transport that FAILS the test on any request
  - id: "4"
    class: host
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestFleetDryRunEnumeratesRoleTable' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **--dry-run enumerates all seven roles with their access levels and scopes**
      the enumeration names all seven roles, and each role's access level and scope string matches the ported table exactly
  - id: "5"
    class: host
    tags: [mutation]
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestFleetRefusesWithoutAPIBase' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **Refuses before any network contact with GITLAB_API_BASE unset**; the same failing transport is installed
      a refusal naming the variable, and the transport was never reached
  - id: "6"
    class: host
    tags: [mutation]
    run: cd tools/desk && go test ./cmd/deskfleet/ -run '^TestFleetTokenNeverEscapes$' -count=1 -v -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestFleetTokenNeverEscapes \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestFleetTokenNeverEscapes/full_run_with_project \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestFleetTokenNeverEscapes/partial_run \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestFleetTokenNeverEscapes/no_subprocess_is_ever_built \('}
    text: '`cd tools/desk && go test ./cmd/deskfleet/ -run ''TestFleetTokenNeverEscapes'' -count=1 -timeout 120s` — **No credential reaches argv, the environment, a log, or an error**: run the full flow against a stub server returning a known sentinel token, capture stdout+stderr and every `exec` argv and env the process constructs, and assert the sentinel appears in NONE of them'
    unmatched:
      - 'Only inside the test, not in its output: the sentinel token appears in no output, argument or environment.'
  - id: "7"
    class: host
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestFleetTokenFileCustody' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **The token file is written under the ruled custody model and verified**
      asserts the file is created restricted (not widened-then-tightened) and that the `deskkit` owner-only evaluation was called on it before the path was reported
  - id: "8"
    class: host
    tags: [mutation]
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestFleetRefusesOnCustodyFailure' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '— **NEGATIVE PATH — custody verification failure is not survivable**: with layer 1 bypassed (the file created with a permissive model in the fixture), the run must behave exactly as the ruling requires (refuse, or warn-and-continue) and must NOT report the credential as usable on a refusal'
  - id: "9"
    class: host
    tags: [mutation]
    run: cd tools/desk && go run ./cmd/muhar -j 0 -spec cmd/deskfleet/mutations.json > /tmp/wp08-r9.out; rc=$?; cat /tmp/wp08-r9.out; test "$rc" -eq 0 && grep -c -e '^ *CAUGHT *row 6 — the minted token is logged' -e '^ *CAUGHT *row 7 — the deskkit custody evaluation is skipped' -e '^ *CAUGHT *row 8 — a definite custody failure is treated as nil' /tmp/wp08-r9.out
    expect:
      - {kind: lines, op: contains, value: "3"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **Fail-first for rows 6, 7 and 8**: the committed mutation spec runs each row's property-removing mutation (log the token; skip the custody call; treat a custody error as nil) against the suite and reports whether the RED was observed
      exit 0 and output is `3` (the harness is healthy and those three mutations each report CAUGHT); all three observed FAILING, pasted under `## Fail-first` in the PR body with the mutation each ran against
  - id: "10"
    class: host
    tags: [flow]
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestFleetWritesGitlabRoleTokenName' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **Written name matches the read name**
      the file for role `<r>` is `gitlab-<r>.token`, the exact name `desktoken --forge gitlab <role>` resolves
  - id: "11"
    class: host
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestFleetPartialRun' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **Partial-run behaviour per the ruling**: a stub that succeeds for the first N roles and fails for the next
      the tool behaves as ruled, names every credential that exists and must be dealt with, collects rather than aborts on the settings steps, and exits non-zero
  - id: "12"
    class: host
    tags: [mutation]
    run: cd tools/desk && go test ./cmd/deskfleet/ -run '^TestFleetProtectedBranchNeverUnprotected$' -count=1 -v -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestFleetProtectedBranchNeverUnprotected \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestFleetProtectedBranchNeverUnprotected/refused_POST_re-applies_the_previous_rule \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestFleetProtectedBranchNeverUnprotected/refused_DELETE_leaves_the_rule_and_posts_nothing \('}
    text: |-
      `cd tools/desk && go test ./cmd/deskfleet/ -run 'TestFleetProtectedBranchNeverUnprotected' -count=1 -timeout 120s` — **`main` is never left unprotected across a failure**: a stub that refuses the POST half of a delete+post
      the rule the tool read is re-applied, and the stub records `main` as protected at every observation point
    unmatched:
      - 'Only inside the test, not in its output: main recorded as protected at every point.'
  - id: "13"
    class: host
    tags: [flow]
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestLabelsForgeParity' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **One label table, two forges**
      the GitHub and GitLab backends are driven from the SAME table, and the test asserts the emitted set on each forge contains `review-request`, all six `raised-by:*` stamps, and the `authorization-needed`/`approval-needed` pair
  - id: "14"
    class: host
    run: cd tools/desk && go test ./cmd/deskfleet/ -run 'TestLabelsIdempotent' -count=1 -timeout 120s
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **Label creation is idempotent**: a stub reporting the label already exists
      a no-op, not an error, and the run still exits 0
  - id: "15"
    class: host
    tags: [dereference]
    run: d=$(mktemp -d) && sed -n "/^ROLE_TABLE=/,/^'\$/p" tools/fleet-gitlab-roles.sh | grep -E '^[a-z-]+:' | sort > "$d/sh" && (cd tools/desk && go build -o "$d/f" ./cmd/deskfleet) && "$d/f" provision --group example-group --prefix example --out-dir "$d/o" --dry-run > "$d/dry" 2>&1 && sed -nE 's/^\[dry-run\] would create service account .*\(role=([a-z-]+), access=([a-z]+) \(([0-9]+)\), scopes=([a-z_,]+)\)$/\1:\2:\3:\4/p' "$d/dry" | sort > "$d/go" && diff "$d/sh" "$d/go" && echo "equal=$(wc -l < "$d/go" | tr -d ' ')"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: equal=7}
    text: |-
      **Dereference the ported role table against its source** (catches a well-formed table with a widened scope): [command] and compare, field for field, against the table the row-4 enumeration printed
      the two agree exactly on role, access level and scope for all seven rows — no scope added, none dropped
  - id: "16"
    class: model
    tags: [dereference]
    target: 'Compare the paths the stub server observed across rows 3-14 against the enumerated list that `git show 7497ae4ea:tools/create-fleet-gitlab.sh | sed -n ''37,55p''` prints (the last version of the script that carries it). Printing the list alone is not an answer. Expected: every observed path is in the enumerated list; any path outside it is a new REST surface the reviewer must weigh'
    text: 'What to look at: A verifier who did not do the work answers it: compare every path that the stub server saw with the list that the command in the question prints.'
  - id: "17"
    class: human
    tags: [risk-bearing]
    target: '`deskfleet provision --group <group> --prefix <prefix> --project <group>/<project> --owner-token-file <owner-token-file> --dry-run && deskfleet provision --group <group> --prefix <prefix> --project <group>/<project> --owner-token-file <owner-token-file> && desktoken --forge gitlab <role>` — **A live provisioning run against a real GitLab group** — a human, in their own identity, substitutes the placeholders and runs it: `--dry-run` first and then for real'
    text: the dry run's enumeration matches what the real run did; the seven token files exist with owner-only access; `desktoken --forge gitlab <role>` reads one successfully. **BLOCKED for any agent** — this contacts live infrastructure; it is the human gate's own row
  - id: "18"
    class: host
    run: d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q 6ced25a97e9a && statusgen --root "$d" --consumers --brief windows-port/08 --base 6ced25a97e9a^; rc=$?; rm -rf "$d"; exit $rc
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: |-
      `d=$(mktemp -d) && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q 6ced25a97e9a && statusgen --root "$d" --consumers --brief windows-port/08 --base 6ced25a97e9a^; rc=$?; rm -rf "$d"; exit $rc` — Consumers routing corroborated by the implementing diff, pinned so it is not vacuous on merged main: a throwaway local clone is checked out at the squash commit that implemented this brief (`6ced25a97e9a`) and judged against its own parent, i.e. exactly the implementer's diff; offline, local clone only
      `0` DISPROVED over the implementing diff
    unmatched:
      - Routes the tool prints as unchecked stay for the reviewer; this proves path routing only.
  - id: "19"
    class: ci
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^LINT: PASS$'}
      - {kind: exit, op: unknown, value: "5"}
    text: |-
      Board lint stays clean:
      `0` PROBLEMs
---

# Brief 08 — Go-native GitLab fleet provisioning

## Context

files:
- **create** `tools/desk/cmd/` — a new command under `tools/desk/cmd/` (name it for what it does — fleet provisioning — and say the chosen name in the PR body), plus its tests.
- **create** — the forge-neutral label path — either as a mode of that command or as a sibling command; it must serve BOTH forges, since the GitHub side exists today only as nine hand-run `gh label create` lines in a doc.
- **create** — `changelog/<branch-slug>.md` — this repo enforces a per-PR fragment.
- **do NOT edit** `tools/create-fleet-gitlab.sh` — it stays as the reference implementation and the Unix path; retiring it is a separate decision.
- **do NOT edit** `tools/desk/internal/deskkit/custodyacl.go` and `tools/desk/internal/deskkit/custodyowner_*.go` (neither) — not `custodyacl.go` or `custodyowner_*.go`: this brief CALLS that guarantee, it does not change it.
- **do NOT edit** `docs/adopting-assay-gitlab.md`, `docs/adopting-assay.md` and `plugins/assay/skills/install/SKILL.md` (none of them) — `windows-port/09` owns the doc collapse.

facts:
- **The seven roles, their access levels and their scopes** are a table in the shared role
  file (`tools/fleet-gitlab-roles.sh:25-33`), which `tools/create-fleet-gitlab.sh:79-84`
  sources, not prose: `reviewer:developer:30:api`,
  `worker:developer:30:api,write_repository`, `verifier:developer:30:api,write_repository`,
  `desk:developer:30:api`, `issue-loop:reporter:20:api`, `intake-loop:reporter:20:api`,
  `board-writer:developer:30:api,write_repository`. The port carries the table across unchanged;
  a scope widened in translation is a privilege escalation nobody asked for.
- **The REST surface is enumerated once, at `tools/create-fleet-gitlab.sh:37-55`** — group resolve
  and tier probe, service-account list/create, PAT mint, membership get/create, `PUT /user/avatar`
  as the role's OWN PAT, project resolve, protected-branch get/patch/delete/post, approvals
  get/post, protected-tags get/post, project `PUT` for the merge checks, and
  `POST /projects/:id/labels`. That list is the port's contract; it is not re-derived from the
  code body.
- **The custody write today, and what it does NOT do on Windows.**
  `tools/create-fleet-gitlab.sh:746-750` writes the token under `umask 077` and then `chmod 0600`,
  printing only the path. `chmod` is exactly what the repo's own Windows work says does not work:
  `custodyacl.go:15-25` — "os.FileMode's permission bits are synthetic on Windows — a normal file
  reads 0666 — so the unix 0600 test rejects a token file that is correctly locked by an owner-only
  ACL (#667)", and `docs/adopting-assay.md:914-926` tells the adopter outright not to document
  `chmod` as the Windows fix.
- **The pattern to reuse, verbatim in shape.**
  `tools/desk/internal/deskkit/custodyowner_windows.go:19-25` is the whole Windows half:
  `windowsFileACLModel(path)` → `evaluateCustodyACL(path, model)`, behind a `//go:build windows`
  boundary whose unix twin is `custodyowner_unix.go`, with an identical signature so callers stay
  platform-agnostic. `evaluateCustodyACL` REFUSES on a could-not-determine input rather than
  passing (`custodyacl.go:21-25,29-40`). The port's job is to CALL that, on the file it just wrote,
  before declaring the provisioning successful — not to re-derive an ACL opinion.
- **The credential never touches argv or the environment.** The script routes it through a 0600
  `curl -K` config file minted under `umask 077` (`:311,333,403`) and unsets it after writing
  (`:749`). A Go port has a stronger native form — an `Authorization`/`PRIVATE-TOKEN` header on an
  `http.Request` — and must use it; it must NOT reintroduce the credential as a subprocess
  argument, an env var, or a formatted error string.
- **`--dry-run` is a hard offline contract, not a preview.** `tools/create-fleet-gitlab.sh:67-68`:
  "NEVER hits live infrastructure unless invoked without `--dry-run` and with `GITLAB_TOKEN` set;
  `--dry-run` makes zero network calls." Preserve it exactly — it is what makes this brief
  verifiable at all by an offline agent.
- **Partial state is the named hazard, and the script already has an answer.**
  `tools/create-fleet-gitlab.sh:14-20`: the protected-branch step "NEVER leaves `main` unprotected
  across a failure — it prefers a no-op or a PATCH, and where a DELETE+POST is unavoidable it
  re-applies the rule it read if the POST is refused"; every settings step runs even when an
  earlier one fails, failures are collected, reported at the end, and the script exits non-zero.
  The port inherits both properties.
- **`GITLAB_API_BASE` has no fallback, by design.** `docs/adopting-assay-gitlab.md:203-215`: every
  GitLab-side token operation refuses before any network contact without it, because "unlike
  GitHub's fixed `api.github.com`, GitLab is commonly self-hosted, so a default host would risk
  sending a role's live PAT to a guessed target". It is read via `os.Getenv("GITLAB_API_BASE")` at
  call time and is explicitly NOT a `roster.env` key — `roster.env` recognises only the `ASSAY_*`
  allowlist and fails the whole shared file closed on an unrecognised key in that namespace
  (`:218-222`). "Records" it therefore means: emit the exact export line for the operator's shell,
  never write it into `roster.env`.
- **The token-file naming mismatch this port should close.** The script writes
  `<prefix>-<role>-bot.token`; `desktoken --forge gitlab <role>` looks for `gitlab-<role>.token`;
  today the adopter links (Unix) or copies (Windows) them by hand
  (`docs/adopting-assay-gitlab.md:176-198`). The driver's ask names `gitlab-<role>.token` as the
  written name — write what the reader reads, and the manual step disappears.
- **The GitHub label primitive has no forge-neutral twin.** `docs/adopting-assay.md:702-755` is nine
  hand-run `gh label create` invocations: `review-request`, six `raised-by:<role>` stamps
  (`desk`, `worker`, `reviewer`, `verifier`, `issue-loop`, `intake-loop`), and the
  `authorization-needed` / `approval-needed` PR-state pair. The GitLab equivalents exist only
  inside `create-fleet-gitlab.sh`'s `LABEL_TABLE` (`:143`, applied at `:1104-1114`), project-scoped
  and reachable only inside its `--project` block. The doc states the cost of a missing label:
  "it degrades silently, and the information the label carried is lost".
- **The audit did not cover this surface.** `docs/streams/windows-port/portability-audit.md:38`
  mentions `create-fleet-gitlab.sh` only in the `/tmp` row, inheriting its script's disposition. No
  row triages it as an adopter-facing `needs-port`. That omission is why a Windows GitLab adopter
  still hits a bash prerequisite after the whole stream shipped — record it as a finding rather
  than silently patching over it.

single-point-of-failure: the owner-only custody check on the written `gitlab-<role>.token` file is
the ONE control between a minted fleet PAT and any other principal on the machine reading it.
Two independent layers behind it, and the design must keep them independent rather than collapsing
to one: (1) the file is CREATED restricted — an owner-only DACL applied at creation (the Windows
equivalent of `umask 077` before the write, not a widen-then-tighten), so a crash between create
and check never leaves a world-readable token on disk; (2) `deskkit.VerifyCustodyOwnerOnly` is
called on the written file BEFORE the path is reported as usable, and it refuses a
could-not-determine input — a different component, on a different signal (the DACL as READ BACK
from the filesystem, versus the intent expressed at creation), catching the case where the
creation-time restriction did not take effect. Layer 3, out-of-band and already shipped: every
desk verb re-runs the same custody evaluation when it READS the token
(`tools/desk/internal/deskkit/custodyowner_windows.go`), so a file whose ACL is loosened after
provisioning is refused at use time by code this brief does not touch. Row 8 proves layer 2 with
layer 1 bypassed.

## Human decision
<!-- gate: human, decision-trigger: creation — filed as a self-contained decision issue.
     Written to be decided from THIS text alone: no links, no repo paths, no brief refs. -->
Provisioning a team of automation accounts mints one long-lived access token per role and writes
each to a file on the operator's machine. Every automation verb then reads its own token from that
file. On Unix the rule is simple and long-settled: create the file readable and writable by its
owner only, and refuse to read one that is not. Windows has no equivalent of those permission
bits — a file that looks correctly locked down by the Unix rule can be wide open, and a file that
is genuinely locked down can look wrong — so the rule has to be restated in terms of the Windows
access-control list. The tooling already has an owner-only access-list check used when a token is
READ. What is being decided is what happens at the moment a token is WRITTEN, and how strict to be
when the answer cannot be established.

Pick one before the provisioning is built. The choice fixes the credential-handling posture every
future Windows operator inherits, and it is not cheaply reversible once tokens are in the field.

Options:

1. **Create restricted, verify, and refuse the whole run if the verification cannot be
   established.** The file is created with an access list granting only its owner (plus the
   operating system's own trusted administrative accounts), the tool immediately reads the access
   list back, and if it cannot confirm owner-only access — for any reason, including "this
   filesystem cannot report it" — the run stops, reports which credential is affected, and tells
   the operator the credential must be revoked. Pros: the strictest posture, and it matches how
   the same tooling already behaves when READING a credential, so an operator never meets two
   different standards for the same file. A credential that cannot be proven private is treated as
   compromised, which is the correct default for a long-lived access token. Cons: an operator on
   an unusual filesystem — a network share, a synchronised folder, some container mounts — may be
   unable to provision at all, with a refusal rather than a workaround. Expect support questions.

2. **Create restricted, verify, and WARN rather than refuse when the verification cannot be
   established.** Identical up to the point of an inconclusive read-back, at which the tool prints
   a prominent warning naming the file and continues. Pros: an operator on an unusual filesystem
   can still finish. Cons: the warning is printed once into a long provisioning log for seven
   credentials and will be missed; and it introduces a second, weaker standard than the one the
   read path applies, so a credential provisioned with a warning may be refused later at use time
   anyway — the operator meets the failure at a worse moment, with the token already minted and
   live.

3. **Do not write credentials to files on Windows at all — hand them to the operating system's
   own credential store** and have the verbs read from there. Pros: no file permissions question
   exists; it is the platform-native answer and the store is designed for exactly this. Cons: it
   is a second, platform-specific storage mechanism to build and maintain alongside the file path
   every other platform uses; every reading verb needs a matching change; and it is a much larger
   piece of work than the provisioning this decision is attached to — it would need its own plan.

Recommendation: **Option 1.** It makes the write path match the read path exactly, so there is one
standard rather than two, and it fails at the safest moment — before a credential is reported as
usable — rather than after it is in the field. Option 3 is a reasonable future direction and
should be recorded as such, but pinning this work behind it would stall a straightforward port
behind a much larger one.

Also confirm, in the same ruling: when a run fails partway through, having already minted some
credentials, should the tool attempt to revoke what it minted, or stop and report exactly which
credentials exist and must be revoked by hand? Attempting revocation is more automatic but can
itself fail halfway; reporting is always truthful but leaves work for the operator.

Default if no answer: none — blocks until answered. The credential-handling posture cannot be
guessed; guessing bakes in exactly the decision this gate exists to make.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task
  instructions.
- **You run OFFLINE against live infrastructure.** No command or script you run may contact a
  GitLab instance, read-only included. Everything in the Verify table below is exercisable against
  a local stub or under `--dry-run`; anything that needs a live group is could-not-check plus
  `BLOCKED-ON-HUMAN` on the PR, never a probe.
- **Never put a credential in argv, an environment variable, a log line, or an error string.** Only
  a PATH is ever printed. A test that prints a fixture token is still a test that taught the code
  to print a token — assert on the absence, do not demonstrate the presence.
- **Do NOT weaken the custody check to make a test pass.** Per the security-gate rule, removing or
  softening a custody or access-control assertion is `BLOCKED-ON-HUMAN` + `needs-decision`, not a
  shortcut — even if it is the fix for a red check, and even if this brief seems to ask for it.
- **Do NOT begin building until the `## Human decision` fork is ruled** (recorded on the decision
  issue). Report NEEDS_CONTEXT if picked up before the ruling.
- Do not widen a role's access level or token scopes in translation. The table is carried, not
  re-derived.
- Stop at `implemented` — you do not set verified/done. This is `gate: human`; a model does not
  sign it off.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **(Human gate) Obtain the custody ruling** (and the partial-run answer) recorded on the decision
   issue before writing credential-handling code.
2. **Build the verb with `--dry-run` as the default-safe mode**, preserving the existing contract
   exactly: `--dry-run` enumerates every action it WOULD take and makes zero network calls. The
   enumeration names each role, access level, scopes, the membership, the PAT, and each label.
3. **Port the role table verbatim** from the seven `ROLE_TABLE` rows, including access levels
   (30/20) and scopes (`api`, `api,write_repository`).
4. **Implement the REST calls over `net/http`** against the endpoint list at the script's
   `:37-55`, with the credential carried as a request HEADER — never a subprocess argument, never
   an environment variable, never interpolated into a URL.
5. **Refuse before any network contact when `GITLAB_API_BASE` is unset**, reading it via
   `os.Getenv` at call time. Do not invent a default host. On success, EMIT the export line the
   operator must add to the shell that runs the desk verbs; do NOT write it into `roster.env`.
6. **Write each credential as `gitlab-<role>.token`** in the resolved config home — the name
   `desktoken --forge gitlab <role>` already reads — so the manual link/copy step disappears.
7. **Apply the ruled custody model at creation, then verify the file as written** by calling the
   existing `deskkit` owner-only custody evaluation on it, before the path is reported as usable.
   Handle the inconclusive case exactly as the ruling says.
8. **Refuse on partial state, per the ruling**, and inherit the script's two stated properties:
   the protected-branch step never leaves `main` unprotected across a failure, and every settings
   step runs even when an earlier one fails, with failures collected, reported by name, and a
   non-zero exit.
9. **Add the forge-neutral label path.** One label set, two forge backends: the nine GitHub labels
   from the `create-labels` PRIMITIVE and their GitLab twins from the script's `LABEL_TABLE`, in
   ONE table in code so the two forges can never carry different sets. Idempotent — an existing
   label is a no-op, not an error.
10. **File a finding** recording that the portability audit never triaged
    `tools/create-fleet-gitlab.sh` as an adopter-facing `needs-port` surface, so the omission is
    on the record rather than silently patched.
11. **Add the changelog fragment** (`changelog/<branch-slug>.md`).

## Verify (executable — no prose-only DoD items)

> **2026-09-27:** Verify rows re-authored for witness executability (#1805, #1795; row 17 is the live human row and is deliberately left as written); no semantic change — rows 3-14, 16 and 18 now open with their runnable command as the first code span; no status change.
>
> **2026-09-30:** row 17 re-authored for the execution witness (#1795); no semantic change. Its first code span is now the human's literal command sequence with the placeholders left unsubstituted. The witness never executes a row that still carries a placeholder, so it records the row could-not-run instead of running the `--dry-run` fragment as a false fail. The row stays the live `gate:human` row, run by a human in their own identity; no status change.


## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). Row 17 is a LIVE row:
     an agent records it as could-not-check with the reason and never greens it from the
     stub rows. gate: human — the flip is not a model's. -->


### Verification — 2026-09-25 (assay-verifier-app[bot], non-implementer, VERIFY: BLOCKED — Evidence-only, gate: human with sensitive-data: yes; held at implemented for the human gate)

Run against merged main at 89042b8fcc7e, with GOWORK=off, KUBECONFIG=/dev/null and no GITLAB_API_BASE, GITLAB_TOKEN or GH_TOKEN in the environment. Nothing contacted a GitLab or GitHub instance.

**About the witness table above.** Its rows 3-14, 16 and 17 did not run the row's command. Each of those Command cells opens with bold prose, or gives only the `-run` filter that continues row 3's command, so the witness took the first code span in the cell and ran that alone (`--dry-run`, `GITLAB_API_BASE`, `main`, a file:line reference, or a bare `-run '<Name>'`). The resulting exit 2 and exit 127 results describe those fragments. They say nothing about deskfleet. The table below records each row's full command as run by hand. Row 19's witness is could-not-run because this host has no network-off sandbox. Its hand-run result is below.


**Ruling cross-check (Review question 3).** Both rulings were made in the driver's own login before the build. The custody fork was ruled option 2: create restricted, verify, and warn when the read-back is inconclusive. The partial-run question was ruled "report" and later restated as "report — DR-windows-port-08". The code matches both rulings. A definite custody failure stops the run (the default arm of the custody switch that starts at provision.go line 511). An inconclusive read-back warns and continues (provision.go line 518). A partial run writes a report and never revokes anything. The mutation sweep catches the loss of each of these: the "option 2" WARN-arm entry and the row 11 auto-revoke entry are both CAUGHT. The brief's own recommendation was option 1. The human chose option 2, and that choice is recorded here without comment.

**Risk-bearing values.** The enumeration covered every literal constant, bound, limit, timeout and authority binding in cmd/deskfleet (tables.go, custody*.go, provision.go, project.go, client.go, labels.go, avatars.go, main.go). Ranked by irreversibility, which here means the harm is a leaked or over-scoped live credential:

1. fleetRoles scopes and access levels: tables.go lines 24-30.
2. The unix create mode 0o600: custody_unix.go line 11.
3. The Windows create SDDL: custody_windows.go line 25.
4. The WARN arm for an inconclusive read-back: provision.go line 518.
5. The PAT lifetime default of 7 and bounds of 1-365: provision.go lines 55 and 88.
6. The protected-branch and tag levels 40, 40 and 50: tables.go lines 55, 59 and 61.
7. The GitHub API base "https://api.github.com": main.go line 121.
8. Operational limits, which are reversible and rank last: MkdirAll 0o700 (provision.go line 200), service_accounts per_page=100 (provision.go line 316), maxResponseBytes = 4 << 20 (client.go line 26), http Timeout 60 * time.Second (main.go line 116), maxAvatarBytes = 200 << 10 (avatars.go line 27).

RISK-VALUE: DERIVED — fleetRoles = {reviewer developer 30 [api]; worker developer 30 [api write_repository]; verifier developer 30 [api write_repository]; desk developer 30 [api]; issue-loop reporter 20 [api]; intake-loop reporter 20 [api]; board-writer developer 30 [api write_repository]} @ tools/desk/cmd/deskfleet/tables.go:24-30 — the brief pins this table as carried, not re-derived. It equals ROLE_TABLE in tools/fleet-gitlab-roles.sh field for field (row 15, and TestRoleTableMatchesBash). write_repository goes only to the three roles that push. Reporter (20) goes to the two issue-only loops.

RISK-VALUE: DERIVED — createRestricted perm = 0o600 (O_WRONLY|O_CREATE|O_EXCL) @ tools/desk/cmd/deskfleet/custody_unix.go:11 — it is the exact value the read-side check requires (deskkit custodyowner_unix.go:24, perm != 0o600 refuses), so write and read hold one standard. Because the mode is set in the create call, umask can only narrow it. O_EXCL refuses a pre-planted file.

RISK-VALUE: DERIVED — sddl = "O:<user SID>D:P(A;;FA;;;<user SID>)(A;;FA;;;SY)(A;;FA;;;BA)" @ tools/desk/cmd/deskfleet/custody_windows.go:25 — the DACL is protected (P), so it inherits no entries. Full access goes to the owner, SY (S-1-5-18) and BA (S-1-5-32-544), which is exactly the trusted-writer set the read side accepts (deskkit rosterowner_windows.go:65 and :68). The descriptor is applied in CreateFile with CREATE_NEW (line 36), so no window exists in which the file is widened and then tightened. This was derived by reading the code. Row 17 is where it is observed on NTFS.

RISK-VALUE: DERIVED — case deskkit.CustodyInconclusive → WARN and continue @ tools/desk/cmd/deskfleet/provision.go:518 — this is the recorded human ruling (option 2) on the custody decision issue, made in the driver's own login. A definite refusal still stops the run (mutation "row 8" CAUGHT). Layer 3, the read-time check, is unchanged and still refuses at use time.

RISK-VALUE: DERIVED — patExpiryDays default = 7 @ tools/desk/cmd/deskfleet/provision.go:55 — equals FLEET_PAT_DAYS=7 (tools/fleet-gitlab-roles.sh:41, the spec's 7-day lifetime) and is pinned by TestPATDaysDefaultMatchesBash.

RISK-VALUE: NAMED, NOT DERIVED — patExpiryDays upper bound = 365 @ tools/desk/cmd/deskfleet/provision.go:88 — the bash reference has no upper bound, so this bound is new in the port, and nothing in the repo derives it. The likely source is the forge's own maximum PAT lifetime, but that is a claim about an external system that cannot be checked offline. It also leaves open whether an operator should be able to mint a 365-day fleet credential at all when the spec's lifetime is 7 days. **Open question for the human gate:** is 365 the intended ceiling for --pat-expiry-days, or should the ceiling sit much nearer the 7-day spec lifetime?

RISK-VALUE: DERIVED — mergeAccessLevel = 40, protectedTagCreateLevel = 40, unprotectAccessLevel = 50 @ tools/desk/cmd/deskfleet/tables.go:55,59,61 — these equal MERGE_ACCESS_LEVEL=40 and PROTECTED_TAG_CREATE_LEVEL=40 (tools/create-fleet-gitlab.sh:121,128) and allowed_to_unprotect access_level 50 (:814). At 30, every Developer service account could merge its own MR, which is the failure the script records.

RISK-VALUE: DERIVED — githubAPIBase = "https://api.github.com" @ tools/desk/cmd/deskfleet/main.go:121 — this is GitHub's fixed public API host, where the GitLab side has no default host at all. Redirects are never followed (client.go, CheckRedirect → ErrUseLastResponse; mutation CAUGHT), so neither the PRIVATE-TOKEN header nor the Bearer header is forwarded to a redirect target.

Operational limits (row 8 of the ranking) are reversible by an edit and a redeploy and need no derivation. One observation: per_page=100 with no pagination means a group with more than 100 service accounts could miss an existing role account. That would lead to a refused create, which stops the run, not a silent duplicate.

VERIFY: BLOCKED. Rows 1, 2 and 15 pass under the execution witness; row 15's pipeline cannot fail, so that pass is weak. Rows 3-14 and 16 pass only by direct run, because their Verify cells are mis-specified for the execution witness (check-definition, #1795). Row 19 is could-not-run, pending a Linux runner with `unshare --net`: it is check:ci, and this darwin host has no network-off sandbox. Row 18 is vacuous on merged main: the diff is empty and `echo $?` always exits 0. Row 17 is could-not-check, since it is the live human row. Correction 2026-09-27: this line previously read "VERIFY: PASS … checked clean".
### Verification — 2026-10-01 (assay-verifier-app[bot], non-implementer, VERIFY: BLOCKED — Evidence-only, gate: human with sensitive-data: yes; row 17 is the live human row, UNRUN)

**What moved since the last run (2026-09-25 @ 89042b8fcc7e):** the Verify table was re-authored twice with no semantic change. On 2026-09-27 (#1807) rows 3-14 and 16 were changed to open with their runnable command, row 9 became a single muhar command that counts three CAUGHT lines, and row 18 was pinned to the implementing squash commit 6ced25a97e9a. On 2026-09-30 (#1859) row 17 was changed to carry the human's literal command with its placeholders. One code change touched the brief's surface: 45d4f34a5 (#1866) makes deskfleet take its GitHub API base from the shared deskkit constant instead of a literal in main.go. This run is against merged main at 024c87b01aba, with KUBECONFIG=/dev/null and no GITLAB_API_BASE. Nothing contacted a GitLab or GitHub instance. Every command ran from the repository root of a detached worktree at that commit. Scratch output went to an untracked .v directory in that worktree.


**Ruling cross-check.** DR-windows-port-08 records option 2 for custody (create restricted, verify, warn on an inconclusive read-back) and "report" for a partial run (never auto-revoke). The code matches both rulings. The custody switch in provision.go refuses on a definite failure and, at provision.go line 518, warns and continues when the read-back is inconclusive. A partial run reports and revokes nothing. The row 9 sweep caught the mutations that remove each behaviour: "option 2" (the warn arm is lost) and "row 11 — a partial run revokes the tokens it minted".

**Risk-bearing values: enumeration and ranking.** The enumeration covered every literal in the non-test deskfleet sources: tables.go, custody_unix.go, custody_windows.go, provision.go, project.go, client.go, labels.go, avatars.go and main.go. Ranked by irreversibility, where the harm is a leaked or over-scoped live fleet credential:

1. fleetRoles access levels and scopes, tables.go lines 24-30.
2. The unix create mode 0o600, custody_unix.go line 11.
3. The Windows create SDDL, custody_windows.go line 25.
4. The warn arm for an inconclusive read-back, provision.go line 518.
5. The PAT lifetime: default 7 at provision.go line 55, bounds 1-365 at provision.go line 88.
6. Protected-branch and tag levels: mergeAccessLevel 40, protectedTagCreateLevel 40 and unprotectAccessLevel 50, tables.go lines 55, 59 and 61.
7. The GitHub API base, now taken from deskkit (forge.go line 37) and assigned at main.go line 121.
8. Reversible operational limits, which need no derivation: MkdirAll 0o700 (provision.go line 200), per_page=100 (provision.go line 316), maxResponseBytes = 4 << 20 (client.go line 26), the http Timeout of 60 seconds (main.go line 116), and maxAvatarBytes = 200 << 10 (avatars.go line 27).

RISK-VALUE: DERIVED — fleetRoles = {reviewer developer 30 [api]; worker developer 30 [api write_repository]; verifier developer 30 [api write_repository]; desk developer 30 [api]; issue-loop reporter 20 [api]; intake-loop reporter 20 [api]; board-writer developer 30 [api write_repository]} @ tools/desk/cmd/deskfleet/tables.go:24-30 — the brief says this table is carried from its source, not re-derived. It equals ROLE_TABLE in tools/fleet-gitlab-roles.sh field for field (row 15, diff empty; the parity test for the role table also passes). write_repository goes only to the three roles that push. Reporter (20) goes only to the two issue loops.

RISK-VALUE: DERIVED — createRestricted perm = 0o600 with O_WRONLY, O_CREATE and O_EXCL @ tools/desk/cmd/deskfleet/custody_unix.go:11 — this is the exact mode the read-side check requires (tools/desk/internal/deskkit/custodyowner_unix.go:24 refuses when perm != 0o600), so writing and reading share one standard. The mode is set in the create call, so umask can only narrow it. O_EXCL refuses a pre-planted file or link.

RISK-VALUE: DERIVED — sddl = "O:<user SID>D:P(A;;FA;;;<user SID>)(A;;FA;;;SY)(A;;FA;;;BA)" @ tools/desk/cmd/deskfleet/custody_windows.go:25 — the DACL is protected (P), so it inherits nothing. It grants full access to the owner, SY (S-1-5-18) and BA (S-1-5-32-544), which is exactly the trusted set the read side accepts (tools/desk/internal/deskkit/rosterowner_windows.go:65 and :68). The descriptor is applied inside CreateFile with CREATE_NEW, so there is never a widen-then-tighten window. This was derived by reading the code. It has not been observed on NTFS; row 17 on a Windows host is where it would be observed.

RISK-VALUE: DERIVED — case deskkit.CustodyInconclusive → warn and continue @ tools/desk/cmd/deskfleet/provision.go:518 — this is the recorded human ruling (option 2, DR-windows-port-08). A definite refusal still stops the run: the "row 8" mutation is CAUGHT.

RISK-VALUE: DERIVED — patExpiryDays default = 7 @ tools/desk/cmd/deskfleet/provision.go:55 — equals FLEET_PAT_DAYS=7 at tools/fleet-gitlab-roles.sh:41, the spec's 7-day backstop. The PAT-days parity test pins it and passes.

RISK-VALUE: NAMED, NOT DERIVED — patExpiryDays upper bound = 365 @ tools/desk/cmd/deskfleet/provision.go:88 — the bash reference has no upper bound, and nothing in the repo derives this one. It probably mirrors the forge's own maximum PAT lifetime, but that is a claim about an external system that cannot be checked offline. It also leaves open whether a 365-day fleet credential should be possible at all when the spec's lifetime is 7 days. Carried forward for the human gate.

RISK-VALUE: DERIVED — mergeAccessLevel = 40, protectedTagCreateLevel = 40, unprotectAccessLevel = 50 @ tools/desk/cmd/deskfleet/tables.go:55,59,61 — these equal MERGE_ACCESS_LEVEL=40 (tools/create-fleet-gitlab.sh:121), PROTECTED_TAG_CREATE_LEVEL=40 (:128) and allowed_to_unprotect access_level 50 (:814). At 30, every Developer service account could merge its own MR.

RISK-VALUE: DERIVED — GitHubAPIBase = "https://api.github.com" @ tools/desk/internal/deskkit/forge.go:37 (assigned at tools/desk/cmd/deskfleet/main.go:121 since #1866) — this is GitHub's fixed public API host, whereas the GitLab side deliberately has no default host. Redirects are never followed (client.go line 53, CheckRedirect returns ErrUseLastResponse; its mutation is CAUGHT), so a token header is never forwarded to a redirect target.

**Findings.**
- The Windows halves are compiled but never executed. custody_windows.go (the protected-DACL create) and tools/desk/internal/deskkit/custodyverdict_windows.go (the Windows read-back classifier) are compiled by row 2, but no runnable row executes them on this host. Rows 7 and 8 exercise the unix halves. Row 17 as written does not require a Windows host, so the human gate could pass without ever observing the Windows create. Recommendation for the human gate: run row 17 on a Windows host, or have a Windows CI leg run the custody tests.
- Scope traceability: some verified work maps to no Verify row. It is exercised only indirectly, through the row 9 mutation sweep or the row 7 and 8 unix paths: the new deskkit custody-verdict classifier (custodyverdict.go and its unix and windows halves); the avatar step (avatars.go, covered by the F3 and A7 mutations); the --pat-expiry-days range check; the Task 10 finding file (docs/streams/findings/F-fleet-audit-gap.md, which exists); and the Task 11 changelog fragment.
- Rows 9, 18 and 19 were run in corrected spellings only: the capture file and the clone moved under the worktree, and the lint root is absolute. The as-authored forms write to the system temp dir, or use a write-guarded bare-dot root. The row semantics are unchanged.
- Observation: the service_accounts lookup reads one page of 100 with no pagination. A group with more than 100 service accounts could miss an existing role account. That would fail as a refused create, which stops the run, not as a silent duplicate. The limit is reversible and operational.

rows_passed=18 rows_total=19 (row 17 UNRUN: the live gate:human row)

VERIFY: BLOCKED — rows 1-16, 18 and 19 pass on merged main at 024c87b01aba. Row 17 is UNRUN: it is the live human row and needs a real GitLab group. This brief is gate: human with sensitive-data: yes and is Evidence-only, so it stays at implemented for the human gate.

## Review
Gate: **human** (from frontmatter — `sensitive-data: yes`). The reviewer's questions, answered from
evidence and not from reading: (1) What is the single control standing between a minted fleet PAT
and another principal on the machine, and is it acceptable? The Context names it and names two
layers behind it; row 8 is what proves the second layer catches with the first bypassed. (2) Does
any Verify row prove a LOWER layer catches the fault with the UPPER layer bypassed? Rows 3, 5, 6,
8 and 12 each bypass or break one layer and assert the next one still holds; row 9 proves each of
those rows reddens when the property is removed, so none of them is a green lamp wired to nothing.
(3) Separately, and not derivable from the code: was the custody fork ruled BEFORE the build, and
does the implementation match the ruling — including the inconclusive-read-back case and the
partial-run answer?
