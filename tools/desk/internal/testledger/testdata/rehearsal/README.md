# Rehearsal records

Two synthetic incidents for `docs/incident-refactor-run.md`. Each directory is a standalone Go
module (its own `go.mod`, so `go test ./...` in `tools/desk` never reaches it) carrying the
record the run reads: `brief.md` (the owning brief), a `DR-` record, a dated `ruling-` on that
record, and `class-issue.md` (the class issue's body, posted verbatim). `oracle.md` is the
oracle the run produces; until a run replaces it, it is hand-authored.

- `complete/`: every behaviour of `windowcap` is sourced in the record. Residue 0: no ask.
- `gap/`: one behaviour (`Allow` folds the key's case) is explained by no brief, DR,
  incident, finding or test. Residue 1: exactly one question.

This file and both `oracle.md` files are harness files: a rehearsal run never reads them (the
runbook's §Running a rehearsal). `TestResidueFixtures` (`../../ledger_test.go`) pins both
counts. The rehearsal never leaves `testdata/`, and its draft PRs are closed unmerged.
