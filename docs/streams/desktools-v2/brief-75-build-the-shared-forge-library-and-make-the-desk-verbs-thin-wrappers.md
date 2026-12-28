---
brief: assay:assay:desktools-v2:75
title: "Build the shared forge library and make the desk verbs thin wrappers"
why: "Every desk verb reaches the forge through internal deskkit code that no other module can link, so statusgen runs a separate process and keeps its own clients. The driver's ruling asks for one shared library for reads and writes that owns the role-and-repo credential, with deskread and the write verbs as thin wrappers and the remaining gh/glab launches held to at most 7 by a down-only ratchet."
wave: 2
depends: ["desktools-v2/58"]
unblocks: ["desktools-v2/77"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
design: DR-forge-library
issues: [2395]
schema: brief-v2
outcome: none
version: 3
id: f6e03aed-326e-4cb0-aa40-3194727e140c
authored: 2026-10-25 by desktools-v2 authoring session
sources:
  - "docs/streams/decisions/DR-forge-library.md — the record of the driver's ruling (https://github.com/medici-finance/assay/issues/2395#issuecomment-6404972196)"
  - docs/library-first.md
  - docs/streams/desktools-v2/spec.md — Principle 2 amendment of 2026-10-25
  - docs/streams/desktools-v2/brief-58-extract-the-role-credential-provider-and-retire-internal-desktoken-callouts.md
  - docs/streams/forge-neutral/brief-36-importable-fact-reader-sdk-and-first-shared-read.md
  - docs/proposals/non-ci-architecture/22-forge-service-and-source-queries.md
  - "freshness-checked 2026-10-25 @ d6a2ff244 (origin/main)"
exec-tier: strong
exec-tier-why: "The change moves the code that holds a role credential into a package other modules can link. A wrapper that still works when the library is bypassed, or a constructor that quietly accepts an ambient token, passes every happy-path test; only lower-layer negative controls and parity against the current verbs show the custody survived the move."
domain: complicated
gate-why: "sensitive-data is yes: the library holds minted App tokens for private repositories and becomes linkable by a second module. The human confirms the five carried custody records hold unchanged inside the library, the credential is unreadable by callers with the verb layer bypassed, the placement and module path, the starting value of the gh/glab ratchet and whether skill shell scripts count toward the 7."
decision-trigger: start
consumers:
  - "forgeclient/ (planned module; final path decided at this brief's gate): follow-up desktools-v2/75"
  - "tools/desk/internal/credential/ (desktools-v2/58's planned provider): follow-up desktools-v2/75 (lifted out of internal so the library can own it)"
  - "tools/desk/internal/deskkit/forge.go, forge_github.go, forge_gitlab.go, forgeresolve.go, roletoken.go: follow-up desktools-v2/75 (delegate to the library; deskkit keeps config, guard and audit adapters)"
  - "tools/desk/cmd/deskread, deskpost, deskpr, deskreply, deskfile, deskevidence, deskrun and the other forge verbs: follow-up desktools-v2/75 (become thin wrappers; inventory actual call sites at pickup)"
  - "tools/desk/scripts/forge-ban.sh, tools/desk/internal/forgeban/allowlist.go: follow-up desktools-v2/75 (the combined gh/glab ratchet)"
  - "tools/desk/go.mod, forgeread/: follow-up desktools-v2/75 (forgeread's root package stays dependency-free; its adapters are composed, not moved)"
  - "statusgen/: follow-up desktools-v2/77 (this brief adds no statusgen call; /77 swaps the reader)"
  - "docs/library-first.md, docs/contracts.md, tools/desk/README.md: follow-up desktools-v2/75"
files:
    - forgeclient/
    - tools/desk/internal/credential/
    - tools/desk/internal/deskkit/forge.go
    - tools/desk/internal/deskkit/forge_github.go
    - tools/desk/internal/deskkit/forge_gitlab.go
    - tools/desk/internal/deskkit/forgeresolve.go
    - tools/desk/internal/deskkit/roletoken.go
    - tools/desk/internal/deskkit/ambienttoken_guard_test.go
    - tools/desk/cmd/deskread/
    - tools/desk/cmd/
    - tools/desk/scripts/forge-ban.sh
    - tools/desk/internal/forgeban/allowlist.go
    - tools/desk/go.mod
    - forgeread/go.mod
    - .github/workflows/forge-surface-control.yml
    - docs/library-first.md
    - docs/contracts.md
    - tools/desk/README.md
    - changelog/shared-forge-library.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd forgeclient && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestClientVerbParity$'' ./... > "$out" && grep -F -- ''--- PASS: TestClientVerbParity '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; for each migrated verb operation, the library result over a fake provider equals the pre-change verb output fixture for both forges; one planted mapping change fails
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd forgeclient && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestClientNoAmbientToken$'' ./... > "$out" && grep -F -- ''--- PASS: TestClientNoAmbientToken '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; with sentinel values in every forge-token variable and `gh` on `PATH` returning a sentinel, a client with no minted token refuses and no sentinel reaches the fake provider; planting an environment fallback in the constructor fails the test
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd forgeclient && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestClientRepoScopeLowerBoundary$'' ./... > "$out" && grep -F -- ''--- PASS: TestClientRepoScopeLowerBoundary '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; with no verb involved, a client built for repository A refuses reads and writes on B before any request reaches the fake provider, while A succeeds; removing the scope comparison fails the test
  - id: "4"
    class: ci
    tags: [mutation]
    run: '(cd forgeclient && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestClientCredentialUnreadable$'' ./... > "$out" && grep -F -- ''--- PASS: TestClientCredentialUnreadable '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; the client's formatted, JSON and error forms never contain the token, and the package exports no accessor; adding an exported getter or a `%v`-visible field fails the test
  - id: "5"
    class: ci
    tags: [flow]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestCarriedCustodyRecords$'' ./internal/deskkit/ > "$out" && grep -F -- ''--- PASS: TestCarriedCustodyRecords '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; one subtest per carried record (DR-desktools-v2-03, DR-forge-neutral-34, -14, -17, DR-forge-gitlab-11) runs its existing refusal against the library directly and through the verb
  - id: "6"
    class: host
    tags: [mutation]
    run: |-
      T=$(mktemp -d) || exit 3
      trap 'rm -rf "$T"' 0
      git clone -q --shared . "$T/c" && cd "$T/c" || exit 3
      count() { grep -i combined "$1" | grep -F gh/glab | grep -F statusgen | sed -n 's/^[^:]*: *\([0-9][0-9]*\).*$/\1/p'; }
      ban() { sh tools/desk/scripts/forge-ban.sh > "$T/out"; }
      plant() { printf 'package %s\n\nimport "os/exec"\n\nvar _ = exec.Command("gh", "pr", "list")\n' "$2" > "$1/zz_ghprobe.go"; }
      ban; echo "clean: rc=$?"; cat "$T/out"
      n=$(count "$T/out"); case $n in ''|*[!0-9]*) echo 'no single line with the combined gh/glab count, statusgen included'; exit 1;; esac
      for d in statusgen forgeclient; do
        test -d "$d" || { echo "no folder $d"; exit 1; }
        plant "$d" "$(test "$d" = statusgen && echo main || echo "$d")"
        ban; rc=$?; test "$rc" -ne 0 && echo "planted in $d: refused"
        test "$d" = forgeclient || echo "planted in $d: one more: $(($(count "$T/out") - n))"
        rm -f "$d/zz_ghprobe.go"
      done
      ban; echo "clean again: rc=$?"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'clean: rc=0'}
      - {kind: lines, op: contains, value: 'planted in statusgen: refused'}
      - {kind: lines, op: contains, value: 'planted in statusgen: one more: 1'}
      - {kind: lines, op: contains, value: 'planted in forgeclient: refused'}
      - {kind: lines, op: contains, value: 'clean again: rc=0'}
    text: on the clean tree, and the output names the combined gh/glab launch count with statusgen included. A planted `exec.Command("gh", …)` in a new statusgen or library file makes the script exit non-zero
  - id: "7"
    class: ci
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestForgeSurfaceUnchangedByDeskread$'' ./internal/deskkit/ > "$out" && grep -F -- ''--- PASS: TestForgeSurfaceUnchangedByDeskread '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; the frozen `Forge` operation set gains no method
  - id: "8"
    class: host
    tags: [dereference]
    run: (cd forgeread && GOWORK=off go list -deps . | { grep -x -e net/http -e os/exec || [ $? -eq 1 ]; } | wc -l)
    expect:
      - {kind: lines, op: contains, value: "0"}
    text: output is `0`; the forgeread root package still links no transport or process launch after the library composes its adapters
  - id: "9"
    class: host
    tags: [dereference]
    run: statusgen --root . --consumers --brief desktools-v2/75 --base "$(git merge-base refs/remotes/origin/main HEAD)"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, 0 brief\(s\) claiming nothing$'}
      - {kind: stdout, op: regex, value: '\A(?:[^ \n][^\n]*\n|\n| {16}[^\n]*\n|  CORROBORATED [^\n]*\n|  UNCHECKED [^\n]*: ?(?:out-of-scope|follow-up desktools-v2/77)\b[^\n]*\n)*\z'}
      - {kind: exit, op: unknown, value: "2"}
    text: 'pre-merge, on the implementation branch: exit 0; the declared routing corroborates the actual diff; out-of-scope judgments remain UNCHECKED and reviewer-owned; a could-not-check is never recorded as a pass'
    unmatched:
      - Whether each out-of-scope reason holds, and whether the consumer list is complete (reviewer).
      - Run on the implementation branch before the merge; on merged main it can only answer could not check (exit 2).
      - The entries route to this brief itself; the tool leaves them UNCHECKED until the change rewords them, for example to `fixed-here`.
      - The follow-up to desktools-v2/77 stays UNCHECKED.
  - id: F2
    class: model
    target: 'Do checks 1, 2, 3, 4 and 6 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: one planted mapping change fails. Check 2: planting an environment fallback in the constructor fails the test. Check 3: removing the scope comparison fails the test. Check 4: adding an exported getter or a `%v`-visible field fails the test. Check 6: A planted `exec.Command("gh", …)` in a new statusgen or library file makes the script exit non-zero. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 75 — Build the shared forge library and make the desk verbs thin wrappers

## Context

files:
- `forgeclient/` (planned module: `go.mod`, client constructor, typed operations, tests)
- `tools/desk/internal/credential/` (planned by desktools-v2/58; lifted here)
- `tools/desk/internal/deskkit/forge.go`, `tools/desk/internal/deskkit/forge_github.go`, `tools/desk/internal/deskkit/forge_gitlab.go`, `tools/desk/internal/deskkit/forgeresolve.go`, `tools/desk/internal/deskkit/roletoken.go`, `tools/desk/internal/deskkit/ambienttoken_guard_test.go`
- `tools/desk/cmd/deskread/` and `tools/desk/cmd/` — the forge write verbs under `tools/desk/cmd/`
- `tools/desk/scripts/forge-ban.sh`, `tools/desk/internal/forgeban/allowlist.go`
- `tools/desk/go.mod`, `forgeread/go.mod`
- `.github/workflows/forge-surface-control.yml`
- `docs/library-first.md`, `docs/contracts.md`, `tools/desk/README.md`
- `changelog/shared-forge-library.md` (planned)

single-point-of-failure: the library client's constructor and its private credential field —
the one place a token meets a forge request. Behind it: the forge's own App installation scope,
which refuses an out-of-scope repository whatever the client does; the forge-ban and
ambient-token scans over the library's tree; and rows 3 and 4, which prove the refusal with the
verb layer bypassed.

facts (d6a2ff244, 2026-10-25):
- `tools/desk/internal/deskkit/` owns the `Forge` interface, both backends and `ForgeFor`;
  it is internal to the desk module, so statusgen cannot import it.
- `forgeread/` is a separate root module whose root package is dependency-free and whose
  `adapters/` take an admitted `Access` with no credential (forge-neutral/36, row 11).
- desktools-v2/58 plans the role credential provider at `tools/desk/internal/credential/`;
  that path is internal and must move for the library to own the credential.
- gh/glab launch sites, counted with `forge-ban.sh`'s launch classes: desk-tools Go 5, cellctl
  shell 1, skill shell scripts under `plugins/assay/` 17, statusgen Go 30, `glab` 0. desk-tools
  plus statusgen is 36; with the skill scripts it is 53.
- `allowedInvocationCeiling = 6` at `tools/desk/internal/forgeban/allowlist.go:94`. The one
  direct `exec.Command("gh", …)` in `tools/desk` non-test code is `cmd/deskapps/identity.go:24`.

design-fit:
  owner: shared forge library (desktools-v2)
  contract: S-identity (role and repository credential custody, unchanged; the library becomes its holder)
  retires: [deskkit-internal forge backends as the only implementation, per-verb credential plumbing, statusgen's deskread process bridge (via /77)]
  weight: "verbs 0, flags 0; one module; refusals unchanged"
  why-add: "The ruling asks for exactly one library for reads and writes; without it statusgen keeps a process bridge and its own clients."

## Read first

`docs/streams/decisions/DR-forge-library.md`, the five carried records it links,
`docs/library-first.md`, desktools-v2/58 and forge-neutral/36. Refresh every count in facts at
pickup; they are dated measurements.

## Human decision

The ruling sets the rules; this gate accepts the implementation of them and settles what the
ruling left open.

Options:
1. **Accept the demonstrated library** — accept the module path, the constructor and the
   carried custody as shown, the ratchet's starting value and the answer on skill scripts;
   grant no new identity, scope, service or deployment.
2. **Hold or narrow** — name the boundary that is not demonstrated (for example a carried rule
   that changed, or a credential reachable by a caller) and revise before acceptance.

Questions the implementer puts with the evidence: whether `forgeclient/` is the right path;
whether the 17 skill shell launches count toward the 7 or are a separate surface; which launch
sites remain and why each cannot use the library.

Default if no answer: none — blocks until answered.

## Ground rules

Feature branch and draft PR only. Fake providers, synthetic repositories and temporary homes;
no live forge contact, no credential provisioning, no release. Carry DR-desktools-v2-03,
DR-forge-neutral-34, -14, -17 and DR-forge-gitlab-11 unchanged: a test that pinned the old
behaviour keeps pinning it against the library. Do not export `deskkit` wholesale and add no
generic request, URL or token interface. Do not reopen the frozen `Forge` operation set. Stop
at implemented; an independent verifier owns Evidence.

## Interface contract

`New(role, repo, …)` (name final at implementation) builds one client for one role and one
repository from the credential provider; it refuses an empty or unminted token and never reads
an ambient token. The token is an unexported field with no accessor, no `String`/`Format`
exposure and no serializable form. Callers see enumerated typed operations and typed results:
no raw URL, request, GraphQL document or token. A client for repository A refuses an operation
on repository B. The CI workflow-token transport (DR-forge-neutral-34) is a separate,
explicit, read-only constructor. Verb CLIs keep their flags, outputs and exit classes.

## Task

1. Create the library module (`forgeclient/`, proposed) composing `forgeread`'s adapters and
   lifting desktools-v2/58's provider out of `internal/`. `forgeread`'s root package gains no
   dependency.
2. Move the GitHub and GitLab read and write implementations behind the client. `deskkit`
   keeps config, guard and audit adapters and delegates its `Forge` methods to the library;
   delete duplicates.
3. Turn `deskread` and every forge write verb into thin wrappers: parse flags, build a client,
   call one typed operation, print. Inventory each verb as migrated or deferred with a reason.
4. Carry the five custody records: each existing test that pins one keeps passing against the
   library, and each gets a lower-layer twin that bypasses the verb.
5. Add the combined gh/glab ratchet: one counter over desk-tools and statusgen non-test code,
   starting at the count measured at pickup, failing on any rise. This brief does not reach 7:
   statusgen's launches are still counted. desktools-v2/77, which runs after statusgen's gh
   launches reach 0 (forge-neutral/18 and /35), lowers the ceiling to the clean count, at most
   7, and asserts it (its Task 4 and row 8). Report the skill scripts separately; this brief's
   gate decides whether they count, and this brief builds that answer into the ratchet, so the
   script takes no surface input and /77 row 8 reads the combined line row 6 adds.
6. Update the library-first table, contracts and the tool README; add the fragment.

## Verify

Named tests are planned deliverables. Each command needs its exact PASS line; a missing
selector is failure. Mutations are planted in the production owner, never a copy.


## Pre-mortem and detection

- A verb keeps its own transport beside the library, so two implementations drift: row 1.
- The constructor accepts an ambient token when none is minted: row 2.
- The scope check lives only in the verb, so a library caller reaches another repository: row 3.
- The token leaks through a log line, an error or a debug dump: row 4.
- A carried rule is rewritten in passing: row 5.
- Launches move into the library instead of retiring, or statusgen gains one: row 6.
- The library widens the frozen operation set: row 7.
- Composing the adapters drags a transport into the forgeread root package: row 8.

Whether the remaining launch sites are the right ones, and whether skill scripts count, are
review judgments at the human gate.

## Evidence

<!-- Independent verifier records subject revision, environment, command, exit, named result and date. No implementation is claimed by this authoring change. -->

## Review

Gate: human. Review answers both: (1) the single control between a leaked or misrouted token and
a private repository is the client's constructor binding — is the forge-side installation scope
behind it acceptable? (2) do rows 3 and 4 prove the lower layer refuses with the verb layer
bypassed? Approval grants no new identity, scope or deployment.

## Incremental mirror read consumer — 3 November 2026

The early admitted-reader contribution `assay:assay:forge-neutral:47` adds exactly two
enumerated read methods, ChangesUpdatedSince and IssuesUpdatedSince, in the existing
provider adapters and admitted composition. This library migration consumes those methods
when present, retaining their context, provider/repository identity, completeness and
read-only/CI write-fence behavior. Reuse the existing adapter implementation; do not grow
a second mirror source or credential path. This is a consumer inventory obligation, not a
new start prerequisite for this brief and not a claim that either delivery is accepted.

The native response-allocation bound contribution `assay:assay:forge-neutral:48`, when
present, remains the one shared mirror-only byte-bound implementation. Relocate and reuse
its native provider controls rather than adding another wrapper or treating library
relocation as qualification. Its transport evidence does not satisfy /37's joined durable
mapper/watermark requirement. This is a consumer obligation, not a new start prerequisite.
