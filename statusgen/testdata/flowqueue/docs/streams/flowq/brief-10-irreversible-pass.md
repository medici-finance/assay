---
brief: flowq/10
title: Irreversible pass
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
# Irreversible pass

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci | `go test ./...` | exit 0 |


## Evidence

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `go test ./...` | pass exit=0 | sha256:0123456789ab | 2026-10-01 | verifier-model @ aaaaaaaaaaaa | base=bbbbbbbbbbbb red rc=1 · head=aaaaaaaaaaaa |

**VERIFY: PASS**

