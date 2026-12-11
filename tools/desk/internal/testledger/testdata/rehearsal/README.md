# Rehearsal records

Two synthetic incidents for `docs/incident-refactor-run.md`. Each directory is a standalone Go
module (its own `go.mod`, so `go test ./...` in `tools/desk` never reaches it) carrying the
record the run reads: `brief.md` (the owning brief), a `DR-` record, a dated `ruling-` on that
record, and `class-issue.md` (the class issue's body, posted verbatim). `oracle.md` is the
oracle the run produces; until a run replaces it, it is hand-authored.

This file and both `oracle.md` files are harness files: a rehearsal run never reads them
(`docs/incident-refactor-rehearsal.md`). `TestResidueFixtures` (`../../ledger_test.go`) pins
what each record holds. The rehearsal never leaves `testdata/`, and its draft PRs are closed
unmerged.
