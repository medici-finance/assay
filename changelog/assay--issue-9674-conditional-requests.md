### Fixed
- `deskd` asks GitHub for a repo's issue lists conditionally again. It used to
  forget every list between poll cycles, so each cycle read every list in full.
  It still reads in full on its first cycle, after a token change, after a
  refresh of one issue, and whenever the last read's rows were not stored or
  are no longer in the index (for example, `--rebuild-derived` was run beside a
  live server).
- Stricter next-page address reading in `deskd`.

### Changed
- `cells.yaml` may list each repo only once, across all cells and ignoring
  case. A file that repeats one is refused with the repo and the cell that
  already has it, so check yours before upgrading: `deskd` will not start on it.
