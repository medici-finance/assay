---
brief: smoke:sg:demo:01
title: Held by work that nobody can read
why: >-
  The brief waits for one in a repository whose name is not published, so nobody
  can tell whether it may start.
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
id: 4f8c2d1a-9b3e-4c7a-8f21-0a1b2c3d4e5f
supersedes: []
gates:
  - on: "rec:ingest/06"
    type: ordering-gate
    reason: the ingest has to land first
authored: 2026-08-22 by the derived-board example
sources: ["the example itself"]
---

# Brief 01 — held by work that nobody can read

## Context
files:
- `docs/streams/graph-repos.yaml`

## Task
1. Wait for `rec:ingest/06`.

## Verify
| # | Command | Expect |
|---|---------|--------|
| 1 | `test -d docs` | exit 0 |

## Evidence
