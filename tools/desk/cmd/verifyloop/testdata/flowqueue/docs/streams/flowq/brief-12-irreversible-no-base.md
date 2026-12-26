---
brief: flowq/12
title: Irreversible no base
wave: 0
depends: []
unblocks: []
effort: S
value: med
gate: model
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
issues: []
schema: brief-v1
why: |
  Queue contract fixture.
authored: 2026-10-18 by test-fixture
sources: []
---
# Irreversible no base

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci | `go test ./...` | exit 0 |


## Evidence

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `go test ./...` | pass exit=0 | sha256:0123456789ab | 2026-10-01 | verifier-model @ aaaaaaaaaaaa |

**VERIFY: PASS**

