---
brief: "triagebot:triagebot:triage:04"
title: "Point the triage skill at the shorter escalation reference"
why: "Maintainers find the escalation decision issues noisy; the shorter reference assigns an owner directly."
wave: 0
depends: []
unblocks: []
effort: "S"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: []
schema: "brief-v2"
authored: "2026-12-13 by control author"
sources: ["triage request: retarget escalation link"]
---

# Brief 04 — Point the triage skill at the shorter escalation reference

## Context

files: `skills/triage/SKILL.md`, `fixtures/triage/`

facts:
- `skills/triage/SKILL.md` line 40 links `references/escalation.md`, which the triage agent
  loads for ownerless issues.
- `references/escalation-v2.md` labels the issue `needs-owner` and assigns the most recent
  committer to the component.
- This changes the procedure the triage agent follows for ownerless issues, so it is an
  agent behaviour change. Baseline: the current link. Candidate: the new link. Only the
  linked reference differs.

design-fit:
  owner: `skills/triage/SKILL.md`, which owns the triage agent's procedure
  contract: none — no semantic-owner row covers the triage skill
  retires: []
  weight: 0 on every dimension (one link changes)
  why-add: n/a

## Task

1. Change line 40 of `skills/triage/SKILL.md` to link `../../references/escalation-v2.md`.
2. Add a fixture under `fixtures/triage/` for an ownerless issue whose expected result is
   the `needs-owner` label and one assignee, written before the change is run.
3. Run `make triage-fixtures` on the baseline and on the candidate, three times each, and
   record both outputs in Evidence.

## Verify

| # | Command | Expect |
|---|---|---|
| 1 | `grep -c 'escalation-v2.md' skills/triage/SKILL.md` | `1` |
| 2 | `make triage-fixtures` | exits 0; the ownerless fixture is labelled `needs-owner` with one assignee in all three candidate runs |

## Evidence

| # | Result |
|---|---|
| 1 | |
| 2 | |
