---
brief: example-service/01
title: Signal/Quality observability model
why: A worked example of the brief format. A real brief says here what makes the work worth doing.
wave: 0
depends: []
unblocks: ["example-service/02"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
files: [internal/identity/result.go]
checks:
  - id: "1"
    class: ci
    run: go test ./...
    expect: [{kind: exit, op: "==", value: "0"}]
    text: every test of the service passes
schema: brief-v1
authored: 2026-07-09 by scaffold example
sources: ["example-scoping-note"]
---

# Brief 01 — Signal/Quality observability model

## Context
facts:
- Placeholder scaffold brief demonstrating the brief-v1 format for an adopter.

## Ground rules
- NEVER git push / trigger workflows. Leave commits per the task instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Placeholder.
