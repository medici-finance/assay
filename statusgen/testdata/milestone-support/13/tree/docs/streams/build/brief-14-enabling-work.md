---
brief: assay:assay:build:b-14
title: Enabling work
why: "Brief 12 depends on it; it contributes to no milestone."
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v4
version: 1
id: 00000000-0000-4000-8000-000000001314
reader-requirements:
  schema: reader-requirements-v1
  required:
    - operation: syntax
      schemas: [brief-v4]
      semantics: []
authored: 2026-11-01 fixture
sources: ["fixture: enabling-work"]
---

# Brief 14 — Enabling work

## Context
files:
facts:
- nothing

## Task
1. Nothing.

## Verify
| # | Command | Expect |
|---|---------|--------|
| 1 | `true` | exit 0 |
