---
brief: assay:assay:desk-containers:37
title: cellctl projects the cell dev-env file path to each role and gives the coordinator its write verb
why: >-
  The contract only holds if the launcher enforces it: the file's path must reach the roles that
  read it, the coordinator must be the one role able to change it, and every change must leave a
  record. This brief makes cellctl check the file, export its path, refuse a cell that cannot
  prove the coordinator is the only writer, and give the coordinator a verb that writes the file
  and its change receipt.
wave: 2
depends: [desk-containers/35]
unblocks: [desk-containers/38]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  The launcher decides which role windows can reach a credential file and which can write it.
  The human confirms the per-role projection, the write-surface proof, and whether reviewer
  slots that build untrusted heads keep the write reach to the cell database that every role
  has today.
decision-trigger: creation
issues: [6615]
decision-issue: 6615
schema: brief-v2
version: 4
authored: 2026-11-16 by assay-worker-app (issue #6615)
sources:
  - "Issue #6615, the driver's ruling and amendment on it (cited in `## Human decision`)."
  - "docs/streams/desk-containers/brief-35-cell-dev-env-file-contract.md: the contract this brief enforces."
  - "docs/streams/decisions/DR-desk-containers-34.md: per-role read isolation and write-path rules for role secrets."
  - "freshness-checked 2026-11-16 @ 0d369ac33 (origin/main): tools/desk/cmd/cellctl/{envkeys.go,launch.go,celldb.go,check.go,rolesecret.go,kube_compat.go,codex_environment.go,desk.go}, docs/postgres.md."
exec-tier: strong
exec-tier-why: >-
  Per-role custody across host and container surfaces, and a reconciliation with an existing
  ruled custody record; a missed surface hands a credential to the wrong window.
domain: complicated
outcome: none
consumers:
  - "tools/desk/cmd/cellctl/envkeys.go: follow-up desk-containers/37 (CELL_DEV_ENV_FILE key)"
  - "tools/desk/cmd/cellctl/launch.go, celldb.go, codex_environment.go, kube_compat.go: follow-up desk-containers/37 (per-role projection; refusal where the surface cannot prove the writer)"
  - "tools/desk/cmd/cellctl/check.go: follow-up desk-containers/37 (file and surface rows)"
  - "tools/desk/cmd/cellctl/devenv.go (planned): follow-up desk-containers/37 (coordinator write verb and change receipts)"
  - "docs/cellctl.md, docs/postgres.md: follow-up desk-containers/37 (launcher behaviour; the cell database pointer's class)"
files:
    - tools/desk/cmd/cellctl/envkeys.go
    - tools/desk/cmd/cellctl/launch.go
    - tools/desk/cmd/cellctl/celldb.go
    - tools/desk/cmd/cellctl/check.go
    - tools/desk/cmd/cellctl/desk.go
    - tools/desk/cmd/cellctl/codex_environment.go
    - tools/desk/cmd/cellctl/kube_compat.go
    - tools/desk/cmd/cellctl/devenv.go
    - tools/desk/cmd/cellctl/devenv_test.go
    - docs/cellctl.md
    - docs/postgres.md
    - changelog/cellctl-dev-env-file.md
checks:
  - id: "1"
    class: host
    tags: [flow]
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDevEnvProjection$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDevEnvProjection '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDevEnvProjection \('}
    text: Named PASS; coordinator and reviewer windows, and worker and verifier windows that bind no role secret, get the path variable; a worker or verifier window that binds a role secret does not, and intake does not; a stale inherited value is removed.
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: coordinator and reviewer windows, and worker and verifier windows that bind no role secret, get the path variable; a worker or verifier window that binds one does not, and intake does not; a stale inherited value is removed'
  - id: "2"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDevEnvCheck$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDevEnvCheck '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDevEnvCheck \('}
    text: Named PASS; a symlink, a file inside a worktree, a group-writable file, a file whose only grant to another identity is an ACL right to append, to change permissions or to change owner, a file owned by a non-coordinator role, a directory on its path whose only grant to another identity is an ACL right to change permissions, and one whose only such grant is an ACL right to change owner, a directory on its path another identity can write (a sticky-bit directory included, even where the next component is owned by the coordinator), undeterminable ownership or ACL state, a file on a filesystem whose kind a stub reports as outside the allow-list of known local kinds, a file on an allow-listed kind mounted to ignore ownership, a directory on its path on either of those two kinds, and a single-user cell each fail check; a passing check writes the identity and mount record, including each window's role-secret reach; the dry run contains no fixture value.
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: check fails for each file, ACL, directory, ownership and filesystem condition the row lists and for a single-user cell; a passing check writes the identity and mount record with each window''s role-secret reach; the dry run has no fixture value'
  - id: "3"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDevEnvWriteVerb$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDevEnvWriteVerb '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDevEnvWriteVerb \('}
    text: Named PASS; set and unset from the coordinator rewrite the file, change the nonce line, and append a receipt with the sha256 and the names changed, no value; a name outside the allow-list and a 7-character value refuse; the same verb from a worker, reviewer or verifier window refuses.
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: set and unset from the coordinator rewrite the file, change the nonce line and append a receipt with the sha256 and changed names but no value; a name outside the allow-list and a 7-character value refuse; the same verb from a worker, reviewer or verifier window refuses'
  - id: "4"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDevEnvMounts$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDevEnvMounts '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDevEnvMounts \('}
    text: Named PASS; on a container cell the generated mounts are read-write for the coordinator container only and read-only for the reviewer container and for worker and verifier containers that mount no role secret; a worker or verifier container with a role secret mounted has no dev-env mount; intake has no mount; a role's directory bind (the incoming directory or a role config directory) that contains the dev-env file, its directory or the launcher anchor refuses before launch, because each is in the launch plan's protected paths; the dev-env file mount and the verifier's record mount are admitted by exact source only, and a bind of any other file from the same directory still refuses.
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: mounts are read-write for the coordinator container only, read-only for the reviewer and for worker and verifier containers with no role secret, absent for a worker or verifier with one and for intake; a directory bind that contains the dev-env file, its directory or the launcher anchor refuses before launch; the file and record mounts are admitted by exact source only'
  - id: "5"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestRoleSecret'' > "$o" 2>&1; rc=$?; grep -E -e ''^--- (PASS|FAIL): '' "$o"; exit "$rc")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: '>=', value: "6"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestRoleSecretScope \('}
      - {kind: stdout, op: excludes, value: '--- FAIL'}
    text: The role-secret tests still pass, none fails.
    unmatched:
      - The number 6 was counted on 30 November; raise it when tests are added. A skipped test prints no PASS line and lowers the count.
  - id: "6"
    class: host
    env: host
    run: statusgen --root . --lint --acceptance-forge
    expect:
      - {kind: stdout, op: contains, value: 'LINT: PASS'}
      - {kind: exit, op: ==, value: "0"}
    needs: [forge]
    text: 'exit 0; output contains "LINT: PASS".'
  - id: "7"
    class: host
    env: tree
    run: statusgen --consumers --brief desk-containers/37 --base $(git merge-base origin/main HEAD)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, 0 brief\(s\) claiming nothing$'}
      - {kind: exit, op: unknown, value: "2"}
    text: 'Pre-merge, on the implementation branch: exit 0.'
    unmatched:
      - The tool prints UNCHECKED for every entry the branch leaves word for word, so the change must reword at least one entry with a path (for example to `fixed-here`), or this fails; a branch that does not touch the brief file gets exit 2.
      - For an entry that names several files the tool judges only the first; the reviewer checks the others.
      - 'Runs on the implementation branch only: once the brief is merged there is nothing left to compare with `origin/main` and it answers could not check (exit 2), so from then on it must name the merge with `--delivery <merge commit> --base <its first parent>`.'
  - id: "8"
    class: host
    env: tree
    run: 'o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDevEnvRecordMode$'' > "$o" 2>&1; rc=$?; grep -E ''^--- PASS: TestDevEnvRecordMode '' "$o"; echo "cases=$(grep -c -E ''^    --- PASS: TestDevEnvRecordMode/'' "$o") not-passed=$(grep -c -E ''^ *--- (FAIL|SKIP): TestDevEnvRecordMode'' "$o")"; exit $rc'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDevEnvRecordMode \('}
      - {kind: stdout, op: regex, value: '(?m)^cases=(4[1-9]|[5-9][0-9]|[1-9][0-9]{2,}) not-passed=0$'}
    text: 'Named PASS; the launcher record is written at the fixed name in the launcher anchor directory, never under `<cell>/state/`, owned by the pinned launcher identity, which also owns the anchor (`example-launcher` in the fixture), writable only by its owner, and the launcher''s identity is not the coordinator''s nor any other role identity''s; a launcher whose identity is the coordinator''s or any other role identity''s, or is not the pinned identity, or that does not own the anchor, writes no record and fails check; a pre-existing record, anchor or directory above it that is group-writable, writable by an identity other than its owner, owned by `example-operator`, or a symlink fails check and is not reused; a directory above the anchor owned by the coordinator identity and writable only by its owner fails check, and so does a pre-existing record owned by the coordinator identity, neither reused; the anchor, or a directory above the anchor, whose only grant to another identity is an ACL right to delete, to add an entry, to change permissions or to change owner fails check; a pre-existing record whose only grant to another identity is an ACL right to append, to change permissions or to change owner fails check and is not reused; a record, an anchor or a directory above the anchor on a filesystem whose kind a stub reports as outside the allow-list of known local kinds, and one on an allow-listed kind mounted to ignore ownership, fails check, writes no record and is not reused; a launcher whose pin source is unreadable writes no record; a pin, and an install-file path, offered through a variable are never read, so the launcher does not take a variable''s identity as the pinned one; an extra filesystem kind offered through a variable is never read, so a record or anchor on that kind still fails check; on a container cell only verifier containers get the record, as a read-only file mount at the fixed path. Every case above holds whichever pin source `DR-desk-containers-35` picks. Only where it picks the install file, the launcher also writes no record and fails check for each of these install files: one owned by a role identity, one owned by the launcher identity, and one owned by `example-operator`, which is not the system administrator and which a deny-list of role and launcher identities admits; one with a group or other write bit; one with an ACL entry granting write to another identity; one whose only grant to another identity is an ACL right to append, one whose only such grant is an ACL right to change permissions, and one whose only such grant is an ACL right to change owner; one that is a symlink; one under a directory the system administrator does not own, one under a group-writable directory, one under an other-writable directory, and one under a directory that is a symlink; one under a directory whose only grant to another identity is an ACL right to delete, one whose only such grant is an ACL right to add an entry, one whose only such grant is an ACL right to change permissions, and one whose only such grant is an ACL right to change owner; one whose parent is clean but whose directory two levels up is owned by `example-operator`; one on a filesystem whose kind a stub reports as outside the allow-list, one on an allow-listed kind mounted to ignore ownership, and one under a directory on either of those two kinds; and, on a container cell, the install file reaches only verifier containers, as a read-only file mount at the fixed in-container path, and a plan that mounts it into any other container or read-write refuses before launch.'
    unmatched:
      - 'That the subtests are the listed cases and not others: the reviewer ticks the list off against the names.'
      - If DR-desk-containers-35 picks the install file, 24 more cases apply and the least count becomes 65.
---

# Brief 37 — cellctl projects the cell dev-env file

## Context

files: `tools/desk/cmd/cellctl/{envkeys.go,launch.go,celldb.go,check.go,desk.go,codex_environment.go,kube_compat.go}`,
`tools/desk/cmd/cellctl/devenv.go` (planned),
`tools/desk/cmd/cellctl/devenv_test.go` (planned), `docs/cellctl.md`, `docs/postgres.md`,
`changelog/cellctl-dev-env-file.md` (planned).

facts (freshness-checked 2026-11-16 @ 0d369ac33; line numbers re-read on main 2026-11-16):

- `CELL_DB_DSN` and `CELL_DB_PASSFILE` are composed into every role window: `launch.go`
  lines 279-281 (the cell database pointer "composed for every role and absent when the cell
  has none", `c.cellDBEnv(env)`), `celldb.go`, and `docs/postgres.md` ("every role window of
  the cell gets `ASSAY_CELL_DB_DSN`"). `codex_environment.go` forwards both; `kube_compat.go`
  refuses them on a Kubernetes compatibility cell; `desk.go`'s dry run prints the DSN and the
  passfile path. `deskdispatch` strips only `ASSAY_ROLE_SECRET_*` from its children
  (`tools/desk/cmd/deskdispatch/exec.go`, `roleSecretChildEnv`), so review-kit children,
  including reviewer slots that build an untrusted pull-request head, inherit the database
  pointer today.
- `CELL_ROLE_SECRETS` (`envkeys.go`) binds a role secret to worker or verifier only, container
  surface only; `rolesecret.go` checks the file without opening it and appends receipts to
  `<cell>/state/role-secrets.receipts`.
- DR-desk-containers-34 rules that only worker and verifier hold a role secret, that a
  non-holding role must be unable to open the file, and that no non-holding identity may write
  what a holder reads as configuration.

## Read first

- Brief 35, `containers/secrets.md` §4.4 and §5, DR-desk-containers-34.
- `rolesecret.go` (the check and receipt pattern to reuse), `celldb.go`, and the role-environment
  composition in `launch.go`.

## Human decision

Ruled: one file per cell, from which a Verify row receives only the names it declares; names
and the file sha256 are recorded, never values.
Ruled 2026-11-16, by the driver in their own login:
https://github.com/medici-finance/assay/issues/6615#issuecomment-6921966886

Amended: the coordinator role owns and maintains the file and is the only role that may write
it; implementer, reviewer and verifier read it only; the verifier refuses a file any other role
can write; every change records the sha256 and the names added or removed, never values.
Amended 2026-11-16, by the driver in their own login:
https://github.com/medici-finance/assay/issues/6615#issuecomment-6922038844

Open, and not this brief's to answer: brief 35's question of how a surface proves the
coordinator is the only writer, and how the file stays clear of role-secret holders. This brief
depends on brief 35 (`depends:` above) and does not presuppose that answer. Task 2's surface
checks, record and mounts, Task 3's rule that a holding window gets no path, and Verify rows 1,
2, 4 and 8 are written for brief 35's option 1, the recommended one, and apply only if
`DR-desk-containers-35` chooses it; if it chooses another option, they are re-derived from that
record before this brief leaves `todo`. Under brief 35's default, hold, no cell binds a file and
this brief does not start.

Two further questions this brief puts to the driver:

1. **Which reviewer and worker children reach the file's path.** The amendment gives reviewer
   windows read access. DR-desk-containers-34 keeps role secrets from reviewers because reviewer
   slots read untrusted pull-request heads, and its dispatcher strips the role-secret path from
   any child that runs an unblessed head and from every review-kit child. This brief keeps the
   two channels apart by class: the dev-env file holds dev-only, throwaway values (brief 35
   Task 1), so a reviewer that leaks one leaks nothing usable outside a local dev environment;
   role secrets stay on their own channel and never enter the file.
   Recommended: accept, as ruled, for the reviewer window. Alternative: `deskdispatch` strips
   `ASSAY_CELL_DEV_ENV_FILE` from review-kit children and from any worker child that runs an
   unblessed head, as it does the role-secret path, so only the windows, not a slot building an
   untrusted head, can reach it. The question covers both: review-kit children and worker
   children running an unblessed head.
2. **Should reviewer slots that build untrusted heads keep write reach to the cell database?**
   Today every role window, and every child `deskdispatch` starts, including a reviewer slot
   building an untrusted pull-request head, receives the cell database pointer and its passfile
   (facts above), and with them write access to the cell's database. This brief changes none of
   that reach and widens nothing. It asks whether that reach should stand. DR-desk-containers-34
   would not give a role secret to such a slot; the database pointer is a separate channel it
   does not govern.
   Options: (a) keep today's reach and document the database pointer as cell infrastructure on
   its own channel, never placed in the dev-env file; (b) strip the database pointer from
   review-kit children and unblessed-head children, or hand them a read-only role, which breaks
   any review step that writes to the cell's database. Recommended: (a) for windows, with the
   driver choosing between (a) and (b) for reviewer slots building untrusted heads.

Default if no answer: hold. Each answer sets a credential's reach, so neither is taken by
silence, and the brief stays `todo` until both are answered.

This brief leaves `todo` only once `DR-desk-containers-35` (brief 35) is approved.

## Ground rules

- Fixtures use temporary directories and plainly fake values; no real cell, no live database.
- Never weaken a control: role-secret binding, its receipts and its refusals stay as they are.
  The dev-env path variable is never the role-secret variable, and `deskdispatch`'s strip of
  `ASSAY_ROLE_SECRET_*` is unchanged.
- No dry run, check row, receipt or log prints a value from the file.

## Task

1. **Key.** `envkeys.go` gains `CELL_DEV_ENV_FILE` (cell class, absolute path), read only from
   the cell's own `cell.env`.
2. **Check and record (surface rows under brief 35's option 1).** `cellctl check` adds rows,
   without printing a value: the file exists, is a regular file, and lies outside every git
   checkout and worktree; and it passes the surface proof brief 35's decision picks. Under
   option 1: container, a read-write mount for the coordinator container only, and a read-only
   mount only for worker, reviewer and verifier containers that mount no role secret; a worker
   or verifier container with a role secret mounted gets no dev-env mount, so the coordinator's
   writable mount is never shared with a holding container (DR-desk-containers-34, write-path
   clause); host, owned by the coordinator role's identity and writable only by its owner,
   and every directory on its path owned by
   the system administrator, the launcher or the coordinator and writable only by its owner,
   with no sticky-bit exception (a sticky-bit directory another identity can write fails, as
   brief 36 Task 4 refuses it). A cell whose role windows share one OS user binds no file and
   its check says why. Any ownership, mode, access-control or surface state the check cannot
   determine fails the check, as does a filesystem whose kind is not on the allow-list of known
   local filesystem kinds whose reported owner and mode reflect who can write them (brief 36
   Task 4), or an allow-listed kind mounted to ignore ownership; an unknown kind fails, and
   network and user-space filesystem kinds are not on the list. These filesystem rules apply
   to the file, the record, the anchor and every directory above either, and, where the pin
   is kept in an install file, to that file and every directory above it.
   *Writable only by its owner* and the no-follow walk mean exactly what brief 36 Task 4
   defines: every right that can write, replace, rename or remove an entry counts, by mode bit
   or access-control entry, and the walk is a descriptor chain from the filesystem root. The
   launcher records, from the cell's identity map, the coordinator role's identity and, on a
   container cell, each role's mount mode for the file, and for every window the role-secret
   files it can reach (none, or their paths as that window sees them), in one record per
   launcher at a fixed name in the launcher anchor directory (brief 35 Interface contract),
   never under `<cell>/state/`, which the coordinator owns, and never at a path from
   `cell.env`, the cells root or a variable; brief 36 reads that record and refuses when it is
   absent. The launcher writes the record as its own identity,
   which owns the anchor and is none of the role identities (the coordinator's included), and
   the record is writable only by its owner. The launcher identity is the one pinned at
   install with the anchor path (brief 35 Interface contract, launcher identity; brief 36
   Task 4), never read from who owns the anchor. The launcher reads the pin, the anchor path
   and the filesystem allow-list from the one source the verifier reads (brief 35 Interface
   contract, pin storage), and a disagreement between the two fails closed; a pin it cannot
   read from that source writes no record. A launcher whose
   identity is a role identity, or is not the pinned identity, or that does not own the
   anchor, writes no record, binds no file, and its check says why.
   A record, the anchor or any directory above it that any identity but its owner can
   write, or that is a symlink, fails the check rather than being reused, and so does an anchor
   or a directory above it owned by any identity but the system administrator or the launcher,
   and a record owned by any identity but the launcher (brief 35 Interface contract). On a
   container cell the launcher binds that one record file read-only into each verifier container
   at the fixed in-container path and into no other container; the cell directory stays
   unmounted.
   On a container cell, on every option, the dev-env file, its directory and the launcher
   anchor join the launch plan's protected paths, as cellctl adds the cell directory after the
   plan is built (`tools/desk/cmd/cellctl/container_native.go:62`), so a directory bind of any
   role, such as the incoming directory or a role's config directory, that contains one of them
   refuses before launch. The file and the record reach a container only through their own
   file mounts, and those two mounts are the one exemption: the plan's directory-identity check
   and `CheckFiles` (`tools/desk/internal/cellcontainer/config.go`) admit a bind whose source is
   exactly the dev-env file or the record, at its fixed target, for the containers this Task
   names and no other. Neither existing carve-out (`/run/secrets/` targets, directory binds) is
   widened to make room for them; that would weaken a control (ground rules).
3. **Projection.** `cellctl desk` and `up` export `ASSAY_CELL_DEV_ENV_FILE` (the path) into the
   coordinator, reviewer, and the worker and verifier windows that bind no role secret; a
   worker or verifier window that binds one gets no path, and intake gets none, per brief 35.
   A launching shell's stale value is removed, as `celldb.go` does for the database pointer.
   The Codex environment forwards it; a Kubernetes compatibility cell refuses the key by name.
   Whether review-kit and unblessed-head children keep it follows decision 1.
4. **Write verb.** `cellctl devenv set <cell> NAME` (value read from stdin, never argv) and
   `cellctl devenv unset <cell> NAME`. `set` refuses a name outside brief 35's allow-list and a
   value shorter than 8 characters, naming the name and never echoing the value. Each write is
   atomic, rewrites the nonce line with at least 128 bits from the operating system's
   cryptographic random source, and appends to `<cell>/state/dev-env.receipts` (directory
   `0700`, file `0600`, writable by the coordinator role's identity only): time, role, the new
   sha256, names added, names removed, never a value. The verb refuses when run from any role
   window but the coordinator's; that refusal is a client-side check on the window's declared
   role, not the control. The binding control is the surface proof (Task 2; rows 2 and 4): on a
   cell that passes it no other role can write the file whatever verb it runs.
5. **Cell database.** Document in `docs/postgres.md` and `docs/cellctl.md` how the database
   pointer relates to the dev-env file, as decision 2 picks.
6. Changelog fragment.

## Definition of Done

Every Verify row below passes; no output in any test contains a fixture value.

## Verify

All tests below are implementation deliverables, not results claimed by this authoring PR.
Named tests must execute; zero matches or a skip fails independent verification. Rows 1, 2, 4
and 8 apply under brief 35's option 1 and are re-derived with Tasks 2 and 3 if
`DR-desk-containers-35` chooses otherwise; row 4's protected-source case holds on every option.


## Threat model / pre-mortem

- A worker or reviewer window writes the file: rows 2 and 4 (the surface proof, the binding
  control); row 3 covers only the verb's client-side refusal.
- A cell claims a surface it does not provide: row 2 (single-user and undeterminable refusals).
- The value leaks through a dry run, check row or receipt: rows 2, 3.
- The file's path reaches intake, or the role-secret path reaches a reviewer: rows 1, 5.
- The coordinator's writable mount is shared with a container that holds a role secret, or the
  path reaches a window that binds one: rows 1 and 4; brief 36 row 16 refuses the row if it
  happens anyway.
- A holder's broader directory bind exposes the file without a dev-env mount: row 4 (the file
  and its directory are protected mount sources).
- A role window rewrites the launcher record to claim it binds no role secret, or to name
  itself the coordinator: row 8 (the record's owner, mode and anchor); brief 36 row 3 refuses
  a record whose owner is not the launcher identity pinned at install with the anchor path
  (brief 35 Interface contract), so a writer the record does not name as a role is refused too.
- A role identity edits the pin the launcher reads, or the launcher and the verifier hold two
  copies that disagree: brief 35 Interface contract (pin storage, one source, which no role
  identity can write; a disagreement fails closed); row 8. Row 8 writes no record for an
  unreadable pin source and never reads a pin, its path or an extra filesystem kind from a
  variable. Where `DR-desk-containers-35` picks the install file, it writes none for one owned
  by any identity but the system administrator (planted: a role identity, the launcher
  identity and `example-operator`); one another identity can write by a group or other write
  bit, a write ACL entry, or an ACL right only to append, to change permissions or to change
  owner; one that is a symlink; one under a directory the administrator does not own, that
  another identity can write by a group or other write bit or by an ACL right only to delete,
  to add an entry, to change permissions or to change owner, that is a symlink, or that sits
  on a filesystem kind off the allow-list or mounted to ignore ownership, one such directory
  two levels up included; one itself on either of those kinds; and it mounts the install file
  only read-only into verifier containers.
- A role identity edits the filesystem allow-list the launcher reads: it is compiled in, so a
  change to it is a reviewed code change; review-only, beyond the never-read variable case
  in row 8.
- A reviewer slot or an unblessed-head worker child reads a dev value: no row; decision 1 above.
- A reviewer slot building an untrusted head writes to the cell database: no row; today's reach,
  unchanged here; decision 2 above.

## Evidence

_Not yet run._
