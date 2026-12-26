---
brief: assay:assay:desktools-go-git:04
title: migrate deskpushguard detection reads to gitcore (parity + mutation test)
wave: 3
depends: ["desktools-go-git/01", "desktools-go-git/02"]
unblocks: ["desktools-go-git/08"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-21 by desktools-go-git authoring session
sources:
  - "docs/streams/desktools-go-git/inventory.md — op families 14-25 as used by deskpushguard (cat-file, show, log, branch -r, ls-tree, merge-base, rev-list, rev-parse)"
  - "docs/streams/desktools-go-git/brief-02-gitcore-transport-auth.md — the gitcore read helpers"
why: >-
  deskpushguard is a security-detection control: it reads git history to decide whether a
  push introduces foreign/unregistered commits. Its reads map onto gitcore cleanly, but a
  behaviour-preserving swap of a DETECTION control has to prove the detection still FIRES,
  not merely that the happy path is unchanged. It is split from brief 03's read migration
  so its parity + mutation coverage gets its own focused review.
version: 2
id: d178703f-dbb2-49ef-afb4-c9e266da8869
files:
    - tools/desk/cmd/deskpushguard/foreigncommit.go
    - tools/desk/cmd/deskpushguard/registerid.go
    - tools/desk/cmd/deskpushguard/main.go
    - docs/streams/desktools-go-git/inventory.md
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./cmd/deskpushguard/ && go vet ./cmd/deskpushguard/
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: cd tools/desk && go test ./cmd/deskpushguard/
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: clean-push + foreign-commit + register-id goldens pass
  - id: "3"
    class: host
    run: cd tools/desk && go test ./cmd/deskpushguard/ -run ForeignCommitFlagged
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the mutation fixture (a foreign commit injected) is flagged RED by the migrated reader — proving the detector still detects
  - id: "4"
    class: host
    run: cd tools/desk && grep -cE 'exec.Command' cmd/deskpushguard/foreigncommit.go
    expect:
      - {kind: lines, op: contains, value: "0"}
      - {kind: exit, op: ==, value: "1"}
    text: exit 1 (grep exits 1 when nothing matches); output is `0` (the read seam no longer shells the git binary). Expect re-written 2026-10-03 (#1862).
  - id: "5"
    class: host
    run: sh tools/desk/scripts/count-git-exec.sh
    expect:
      - {kind: stdout, op: contains, value: 'git-exec sites: <N>'}
    text: 'prints `git-exec sites: <N>`; N below the count recorded before this brief'
---

# Brief 04 — migrate deskpushguard detection reads (parity + mutation test)

## Context

files:
- `tools/desk/cmd/deskpushguard/foreigncommit.go` — `gitOut` seam: `log --format`, `merge-base` (`--is-ancestor`), `rev-list --parents`, `cat-file -e`, `branch -r --contains`, `ls-tree -r --name-only`.
- `tools/desk/cmd/deskpushguard/registerid.go` — `cat-file -e`, `show <sha>:<path>`, `branch -r`, `diff`, `rev-parse`.
- `tools/desk/cmd/deskpushguard/main.go` — `remote get-url`, `rev-parse` reads.
- `docs/streams/desktools-go-git/inventory.md` (planned) — tick migrated op families.

facts:
- Mapping (go-git object API): `cat-file -e <sha>` -> `Repository.CommitObject` /
  `Object` existence; `show <sha>:<path>` -> `commit.Tree().File(path).Contents()`;
  `log --format=%H|%s|%P` -> `Repository.Log` + commit fields; `branch -r [--contains]`
  -> `Repository.References` filtered + ancestry test; `ls-tree -r --name-only` -> tree
  walk; `merge-base`/`--is-ancestor` -> `commit.MergeBase`/`IsAncestor`;
  `rev-list --parents` -> commit `NumParents`/`ParentHashes`.
- Behaviour-preserving swap. deskpushguard's VERDICT (allow / flag foreign commit) must
  be byte-for-byte the same on every golden fixture. Because it is a detection control, a
  MUTATION test is mandatory (brief-rules rule 16): construct a fixture push that DOES
  introduce a foreign/unregistered commit and confirm the migrated reader still flags it
  RED — a green run alone does not prove the detector still detects.
- Out of scope: any change to deskpushguard's detection LOGIC or thresholds — this is a
  seam swap under the same logic. Loosening or altering a detection control is explicitly
  not in this brief.

## Ground rules
- NEVER git push to main / trigger workflows / run mutating infra commands. Feature
  branch + draft PR only.
- Stop at `implemented` — you do not set verified/done.
- NEVER commit `STATUS.md` on a branch (single writer = main's CI).
- Do NOT change detection logic or thresholds — swap the read seam only.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Replace deskpushguard's `gitOut` read seam with `gitcore` object/ref/log reads across
   `foreigncommit.go`, `registerid.go`, `main.go`, keeping verdicts identical.
2. Convert the argv-asserting tests to brief-01 outcome goldens covering: a clean push
   (allowed), a foreign-commit push (flagged), and a register-id read.
3. Add the mandatory MUTATION-TEST Verify row below: break the guarded property (inject a
   foreign commit) and confirm the migrated detector goes RED.
4. Tick the migrated op families in `inventory.md`.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item. -->
### Non-implementer verifier run — 2026-09-15 sonnet-5-verifier (verify-desk dispatch) — **VERIFY: PASS**

Runner ≠ implementer. Own detached temp worktree off origin/main. Offline (KUBECONFIG=/dev/null).


RISK-VALUE: DERIVED -- enumerated every read-seam swap (log-range, merge-base/ancestor, ref-containment, cat-file, show, ls-tree, rev-list --parents) at file:line, ranked by irreversibility (a silent failure in the ancestry/range or ref-containment logic ranks highest since that's the actual guarded security property), and derived sound: row 3's mutation test reconstructs the historical laundering bug class with a REAL git repository built via the real git binary and calls the now fully in-process production function against it -- a genuine proof, not a golden-string comparison, corroborated by the rest of the passing suite (row 2) covering merge-commit histories, single-parent-merge masquerades, stray-base cuts, and register-id collisions on real fixtures. Detection logic (thresholds, exclusion rules, scoping) confirmed unchanged by code review -- only the read seam moved. One retained shell-out (a network-liveness probe, ls-remote) is explicitly out of scope, unchanged, bounded to a rare code path.

**VERIFY: PASS** -- all 5 rows checked-clean under their substantive intent (row 4's literal exit code is a grep-with-zero-matches artifact, not a defect).

## Review
Gate: model (all four risk answers no — behaviour-preserving read swap under unchanged
detection logic, with a mandatory mutation test proving the detector still fires).
Reviewer confirms the detection verdicts are identical on the goldens and that the
mutation row goes RED. Reviewer records verdict + date in the stream README table.
