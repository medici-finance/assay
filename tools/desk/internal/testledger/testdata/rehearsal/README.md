# Rehearsal records (build-less-brittle/13)

Two synthetic incidents for `docs/incident-refactor-run.md`. Each directory is a standalone Go
module (its own `go.mod`, so `go test ./...` in `tools/desk` never reaches it) carrying the
record the run reads: `brief.md` (the owning brief), a `DR-` record, `class-issue.md` (a
snapshot of the class issue) and `oracle.md` (the oracle the run produces).

- `complete/`: every behaviour of `windowcap` is sourced in the record. Residue 0: no ask.
- `gap/`: one behaviour (`Allow` folds the key's case) is explained by no brief, DR,
  incident, finding or test. Residue 1: exactly one question.

`TestResidueFixtures` (`../../ledger_test.go`) pins both counts. The rehearsal never leaves
`testdata/`, and its draft PRs are closed unmerged.
