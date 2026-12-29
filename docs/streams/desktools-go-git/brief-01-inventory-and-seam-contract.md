---
brief: assay:assay:desktools-go-git:01
title: inventory freeze + gitexec single-seam contract + golden harness + counting CI gate
wave: 1
depends: []
unblocks: ["desktools-go-git/02", "desktools-go-git/03", "desktools-go-git/04", "desktools-go-git/07"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-21 by desktools-go-git authoring session
sources:
  - "docs/streams/desktools-go-git/spec.md — thesis, decisions, boundaries"
  - "Feasibility study of migrating tools/desk off the git binary to in-process go-git (25 op families / ~90 call sites / 14 tools, all routed through per-tool exec.go seams)"
why: >-
  Every later brief swaps a per-tool exec seam for a go-git call. Before any swap, the
  stream needs (a) a frozen inventory of exactly which git operations each tool performs
  so no call site is missed, (b) ONE audited git-binary fallback package so the residue
  has a single home, and (c) behaviour goldens so a seam swap is provably outcome-
  preserving rather than argv-preserving. This brief lays those three foundations and
  stands up the CI grep gate in advisory (counting) mode so its baseline is recorded.
version: 1
id: 55dfa3fd-24e3-43d1-bc1b-e28553431d86
files:
    - tools/desk/internal/gitexec/gitexec.go
    - tools/desk/internal/gitexec/gitexec_test.go
    - tools/desk/internal/gittest/golden.go
    - docs/streams/desktools-go-git/inventory.md
    - tools/desk/scripts/count-git-exec.sh
    - tools/desk/cmd/deskgit/exec.go
    - tools/desk/cmd/deskmerge/exec.go
    - tools/desk/cmd/deskwt/exec.go
    - tools/desk/cmd/deskpr/exec.go
    - tools/desk/cmd/deskreply/exec.go
    - tools/desk/cmd/deskadvisory/advisory.go
    - tools/desk/cmd/deskpushguard/foreigncommit.go
    - tools/desk/cmd/verifyloop/durable.go
    - tools/desk/internal/deskkit/preflight.go
    - tools/desk/cmd/writeguard/
    - tools/desk/cmd/deskboard/
    - tools/desk/cmd/desksourceguard/
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./... && go vet ./internal/gitexec/ ./internal/gittest/
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: cd tools/desk && go test ./internal/gitexec/ ./internal/gittest/
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: golden-harness + gitexec allowlist tests pass
  - id: "3"
    class: host
    run: test -f docs/streams/desktools-go-git/inventory.md && grep -cE -e 'fetch' -e 'push' -e 'merge-base' docs/streams/desktools-go-git/inventory.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "3"}
    text: count >= 3 (the op-family table names the transport + plumbing verbs)
  - id: "4"
    class: host
    run: sh tools/desk/scripts/count-git-exec.sh
    expect:
      - {kind: stdout, op: contains, value: 'git-exec sites: <N>'}
      - {kind: exit, op: ==, value: "0"}
    text: 'prints `git-exec sites: <N>`; rc=0 (advisory/counting mode — does not fail the build yet)'
  - id: "5"
    class: host
    run: grep -cE -e 'deskmerge' -e 'single sanctioned' -e 'allowlist' tools/desk/internal/gitexec/gitexec.go
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "1"}
    text: count >= 1 (the allowlist documents its intended shrink to the deskmerge exception)
---

# Brief 01 — inventory freeze + gitexec seam contract + golden harness + counting CI gate

## Context

files:
- **add** `tools/desk/internal/gitexec/gitexec.go` (planned), `tools/desk/internal/gitexec/gitexec_test.go` (planned) — the single audited `git`-binary fallback seam: one exported runner plus a per-verb allowlist (initially the union of today's verbs; later briefs empty it toward one entry).
- **add** `tools/desk/internal/gittest/golden.go` (planned) — a shared behaviour-golden harness (build a fixture repo, run an operation, snapshot the OUTCOME — refs/objects/tree state/returned values — not the argv).
- **add** `docs/streams/desktools-go-git/inventory.md` (planned) — the frozen op-family table (op family -> tool -> seam site -> go-git mapping / gap), lifted from the spec and the feasibility study; the checklist every migration brief ticks against.
- **add** `tools/desk/scripts/count-git-exec.sh` (planned) — the CI grep that counts `exec.Command("git"` (and `runGit` / `gitOut` seam) sites outside `internal/gitexec`.
- **The per-tool seams it inventories** `tools/desk/cmd/deskgit/exec.go`, `tools/desk/cmd/deskmerge/exec.go`, `tools/desk/cmd/deskwt/exec.go`, `tools/desk/cmd/deskpr/exec.go`, `tools/desk/cmd/deskreply/exec.go`, `tools/desk/cmd/deskadvisory/advisory.go`, `tools/desk/cmd/deskpushguard/foreigncommit.go`, `tools/desk/cmd/verifyloop/durable.go`, `tools/desk/internal/deskkit/preflight.go`, `tools/desk/cmd/writeguard/`, `tools/desk/cmd/deskboard/`, `tools/desk/cmd/desksourceguard/` — the last three for the direct `exec.Command("git",...)` one-offs in `cmd/writeguard/`, `cmd/deskboard/`, `cmd/desksourceguard/`; also deskscanbody's `gitOut` seam (retired by desktools-go-git/03 — the file it lived in, tools/desk/cmd/deskscanbody/exec.go (no longer present), is deleted; its callers now call `internal/gitcore` directly from deskscanbody's main.go).

facts:
- Each tool already routes git through a single seam (`runGit` / `execCommand` /
  `gitOut`), which is what makes this migration a seam-swap. This brief does NOT swap any
  seam yet — it only inventories them, creates the fallback home, and stands up the
  harness and the counter.
- `tools/desk/go.mod` today declares exactly one dependency (`yaml.v3`). This brief adds
  NO new module dependency — `go-git` enters in brief 02. The golden harness uses only
  the stdlib plus the existing `git` binary to build fixtures.
- The CI grep starts in **counting** (advisory) mode: it prints the current count and
  exits 0. It flips to failing (non-zero outside the allowlist) only in brief 08, once
  the migrations have driven the count down. Recording the baseline count now is the
  point.
- `internal/gitexec`'s allowlist is a Go value (a set of permitted verb + tool pairs),
  documented as "counted downward to a single entry — `deskmerge`'s trial merge — by the
  end of the stream" (see brief 07).
- Out of scope: any behaviour change; introducing `go-git`; swapping any seam.

## Ground rules
- NEVER git push to main / trigger workflows / run mutating infra commands. Feature
  branch + draft PR only.
- Stop at `implemented` — you do not set verified/done.
- NEVER commit `STATUS.md` on a branch (single writer = main's CI).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Write `docs/streams/desktools-go-git/inventory.md` (planned): the 25-op-family table keyed by
   op family, listing every seam site per tool and its go-git mapping or gap. This is the
   frozen checklist; later briefs reference rows by op-family number.
2. Create `internal/gitexec`: one exported runner that shells the `git` binary through a
   scrubbed environment (allowlisted env only) and a per-verb+tool allowlist it consults
   before running. Seed the allowlist with today's full verb set. No caller is rewired to
   it in this brief; it is the destination the later briefs point residue at.
3. Create `internal/gittest`: a golden harness that stands up a fixture repo from the
   stdlib + the local `git` binary, runs an operation, and snapshots the OUTCOME
   (resolved SHAs, ref set, tree/blob contents, returned error class) to a golden file —
   asserting outcomes, not argv. Add one worked golden per broad category
   (a read, a diff, a commit) as templates the migration briefs copy.
4. Add `tools/desk/scripts/count-git-exec.sh` (planned): portable (macOS + Linux) grep that counts
   `exec.Command("git"` plus the named seam helpers OUTSIDE `internal/gitexec`, prints
   `git-exec sites: N`, and exits 0. Record the baseline N in the PR body.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item. -->

### Non-implementer verifier run — VERIFY: PASS — 2026-08-26 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `b734dab`
Runner != implementer. Own isolated worktree off `origin/main`, OFFLINE (`KUBECONFIG=/dev/null`). gate: model, all risk no. Deliverables present: tools/desk/internal/gitexec/, .../gittest/, tools/desk/scripts/count-git-exec.sh, docs/streams/desktools-go-git/inventory.md. `tools/desk` is its own module.


**RISK-VALUE: DERIVED** — the process-env allowlist (deny-by-default; admits only vars with no execution surface, drops every git env-injection vector, injects GIT_TERMINAL_PROMPT=0) @ tools/desk/internal/gitexec/gitexec.go:117,140, and the sanctioned (tool,verb) allowlist seeded as the union of today's per-tool seam verbs with the deskmerge trial-merge terminal exception @ :47 — both correct by construction and outcome-neutral (no seam swapped in this brief; scaffolding only). No numeric threshold/timeout; no irreversible literal.

## Review
Gate: model (all four risk answers no — repo-internal Go scaffolding + docs; no
dependency added, no seam swapped, the CI grep is advisory-only). Reviewer records
verdict + date in the stream README table.
