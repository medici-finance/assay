---
brief: flowq/14
title: Guarded without a design record
wave: 0
depends: []
unblocks: []
effort: S
value: med
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v1
why: |
  Queue contract fixture.
authored: 2026-10-18 by test-fixture
sources: []
---
# Guarded without a design record

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci | `go test ./...` | exit 0 |


## Evidence

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `go test ./...` | pass exit=0 | sha256:0123456789ab | 2026-10-01 | verifier-model @ aaaaaaaaaaaa |

**VERIFY: PASS**

