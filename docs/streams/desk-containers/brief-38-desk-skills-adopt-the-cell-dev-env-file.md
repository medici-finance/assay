---
brief: assay:assay:desk-containers:38
title: Desk skills and docker guidance adopt the cell dev-env file
why: >-
  Once the file, admission and launcher exist, the role skills still tell windows to keep their
  own environment files, and the docker guide still shows per-desk env-files for anything a desk
  needs. Agents follow the skills, so until those change the old habit returns. This brief updates
  each role's instructions to match: the coordinator maintains the file, the others read it, rows
  declare names, and no value reaches Evidence.
wave: 3
depends: [desk-containers/35, desk-containers/36, desk-containers/37]
unblocks: [desk-containers/39]
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [6615]
schema: brief-v2
version: 1
authored: 2026-11-16 by assay-worker-app (issue #6615)
sources:
  - "Issue #6615 and briefs desk-containers/35, 36 and 37."
  - "freshness-checked 2026-11-16 @ 0d369ac33 (origin/main): plugins/assay/skills/verify-desk/SKILL.md (\"Rows that need a project secret or a live service\"), plugins/assay/skills/worker-desk/SKILL.md (\"A window holding a project role secret\"), plugins/assay/skills/the-desk/SKILL.md, plugins/assay/skills/pr-review-desk/SKILL.md, docs/docker.md (\"Run a desk\", per-desk env-file table)."
exec-tier: any
domain: clear
outcome: none
consumers:
  - "plugins/assay/skills/verify-desk/SKILL.md: follow-up desk-containers/38 (dev-env rows, names and digest in Evidence, no values)"
  - "plugins/assay/skills/worker-desk/SKILL.md, plugins/assay/skills/pr-review-desk/SKILL.md: follow-up desk-containers/38 (read only, never write, no per-desk .env)"
  - "plugins/assay/skills/the-desk/SKILL.md: follow-up desk-containers/38 (coordinator maintains the file through the write verb)"
  - "docs/docker.md: follow-up desk-containers/38 (per-desk env-files carry model and App settings only)"
files:
    - plugins/assay/skills/verify-desk/SKILL.md
    - plugins/assay/skills/worker-desk/SKILL.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - plugins/assay/skills/the-desk/SKILL.md
    - docs/docker.md
    - changelog/desk-skills-dev-env.md
checks:
  - id: "1"
    class: ci
    tags: [dereference]
    env: tree
    run: grep -F 'ASSAY_CELL_DEV_ENV_FILE' plugins/assay/skills/verify-desk/SKILL.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: '>=', value: "1"}
    text: At least one match.
  - id: "2"
    class: ci
    env: tree
    run: grep -F 'cellctl devenv set' plugins/assay/skills/the-desk/SKILL.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: '>=', value: "1"}
    text: At least one match.
  - id: "3"
    class: ci
    env: tree
    run: grep -F 'dev-env file' plugins/assay/skills/worker-desk/SKILL.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: '>=', value: "1"}
    text: At least one match.
  - id: "4"
    class: ci
    env: tree
    run: grep -F 'dev-env file' plugins/assay/skills/pr-review-desk/SKILL.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: '>=', value: "1"}
    text: At least one match.
  - id: "5"
    class: ci
    env: tree
    run: grep -F '§4.5' docs/docker.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: '>=', value: "1"}
    text: At least one match.
  - id: "6"
    class: host
    tags: [flow]
    env: host
    run: statusgen --root . --lint --acceptance-forge
    expect:
      - {kind: stdout, op: contains, value: 'LINT: PASS'}
      - {kind: exit, op: ==, value: "0"}
    needs: [forge]
    text: 'exit 0; output contains "LINT: PASS"; the skills, the docker guide and the briefs lint together.'
  - id: "7"
    class: model
    env: tree
    target: Review of the four skill diffs against brief 35
    text: |-
      What to look at: Read the four skill diffs beside brief 35's contract. Pass: each role's text matches the contract and no role-secret section was loosened.
      Each role's text matches the contract; no role-secret section loosened.
  - id: "8"
    class: host
    env: tree
    run: statusgen --consumers --brief desk-containers/38 --base $(git merge-base origin/main HEAD)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, 0 brief\(s\) claiming nothing$'}
      - {kind: exit, op: unknown, value: "2"}
    text: 'Pre-merge, on the implementation branch: exit 0.'
    unmatched:
      - The tool prints UNCHECKED for every entry the branch leaves word for word, so the change must reword at least one entry with a path (for example to `fixed-here`), or this fails; a branch that does not touch the brief file gets exit 2.
      - For an entry that names several files the tool judges only the first; the reviewer checks the others.
      - 'Runs on the implementation branch only: once the brief is merged there is nothing left to compare with `origin/main` and it answers could not check (exit 2), so from then on it must name the merge with `--delivery <merge commit> --base <its first parent>`.'
---

# Brief 38 — Desk skills adopt the cell dev-env file

## Context

files: `plugins/assay/skills/{verify-desk,worker-desk,pr-review-desk,the-desk}/SKILL.md`,
`docs/docker.md`, `changelog/desk-skills-dev-env.md` (planned).

facts (freshness-checked 2026-11-16 @ 0d369ac33):

- verify-desk's section "Rows that need a project secret or a live service — witnessed by an
  operator, never by the implementer's report" covers role secrets and the Environment-blocked
  queue; it says nothing about a cell dev-env file.
- worker-desk's "A window holding a project role secret dispatches only work proven trusted"
  covers role secrets only.
- `docs/docker.md` "Run a desk" passes one operator-held env-file to every desk
  (`--env-file=/path/to/desk.env`), and its table sends per-desk settings to a per-desk env-file
  (for example `~/.config/assay/worker-desk.env`). Those files carry model and App settings.

## Read first

Briefs 35, 36 and 37 as merged; `containers/secrets.md` §4.5.

## Ground rules

- Text only; one neutral body per skill. No skill gains a value specific to one deployment.
- Never loosen the role-secret sections; the dev-env text sits beside them.

## Task

1. **verify-desk.** A row whose Env declares names runs with those names from the cell dev-env
   file; Evidence records the declared names and the file sha256 from the run's attestation and
   never a value; a could-not-check from a missing name or a refused file is recorded as such and
   never re-run by hand with a value pasted in. Such a row runs only in a verifier window that
   binds no role secret (brief 36 Task 2); a row that needs both stays could-not-check.
2. **worker-desk and pr-review-desk.** Read the dev-env file, never write it; never create a
   per-desk `.env`; a needed variable goes to the coordinator as a request, and the row declares
   its name, which must be in brief 35's allow-list (`DEVENV_` names only). A worker window that
   binds a role secret does not receive the file's path (brief 37 Task 3).
3. **the-desk.** The coordinator maintains the file with `cellctl devenv set` and `unset` only,
   never by editing it, and dev-only values only.
4. **docs/docker.md.** Per-desk env-files keep model and App settings; dev credentials for
   Verify rows move to the cell dev-env file; point at `containers/secrets.md` §4.5.
5. Changelog fragment.

## Definition of Done

Every Verify row below passes.

## Verify


## Evidence

_Not yet run._
