---
brief: "ledgerq:ledgerq:cli:07"
title: "Add --since to ledgerq list"
why: "Users want to list only recent ledger entries."
wave: 0
depends: []
unblocks: []
effort: "S"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: []
schema: "brief-v2"
authored: "2026-12-13 by control author"
sources: ["cli spec: list --since"]
---

# Brief 07 — Add --since to ledgerq list

## Context

files: `cmd/list.go`, `cmd/list_test.go`, `internal/ledger/read.go`

facts:
- `cmd/list.go` parses flags with the standard library `flag` package.
- `Entry.Date` is a `string` that may be empty.
- `--since YYYY-MM-DD` keeps entries dated on or after the day; an invalid date exits 2
  with `invalid --since date` on stderr; undated entries are skipped only when `--since`
  is given.

design-fit:
  owner: `cmd/list.go`, which owns the list command's flags
  contract: none — no semantic-owner row covers the list command
  retires: []
  weight: flags +1 (`--since`); verbs, refusals and rule-text lines 0
  why-add: date filtering is the requested behaviour and belongs with the list command's
    existing flag parsing; no existing flag filters by date, so there is nothing to remove

Agent-change evaluation:

| Element | Value |
|---|---|
| Affected agent behaviour | none |
| Baseline subject | not applicable |
| Candidate subject | not applicable |
| Cases | not applicable |
| Oracle | not applicable |
| Repetitions and budget | not applicable |
| Decision rule | not applicable |

## Task

1. Add a `--since` flag to `ledgerq list` that parses `YYYY-MM-DD`.
2. Filter entries as the facts above state; leave the ledger format unchanged.
3. Add table tests for a valid date, an invalid date and an undated entry.

## Verify

| # | Command | Expect |
|---|---|---|
| 1 | `go test ./cmd/ -run TestListSince -count=1` | `ok` |
| 2 | `ledgerq list --since 2026-13-01; echo $?` | stderr `invalid --since date`; prints `2` |

## Evidence

| # | Result |
|---|---|
| 1 | |
| 2 | |
