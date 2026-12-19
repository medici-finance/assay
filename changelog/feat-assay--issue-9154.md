### Fixed
- `statusgen --consumers --brief <id> --base <sha>` no longer counts an uncommitted edit that lies wholly inside the brief's `## Evidence` section as putting the brief in the diff. Such an edit records a verification run, not the branch's work. A run by hand after a verifier wrote its Evidence row now gives the same answer as the run inside `statusgen verifyrun` on the clean tree. An uncommitted edit anywhere else in the brief still counts, so the pre-commit authoring loop is unchanged (#9154).

### Changed
- `statusgen verifyrun` prints a bounded, redacted tail of the combined output to stderr for each row that exits 2 or higher. Before, the cause of a could-not-check exit was kept only as the output digest. The tail is console-only and never written into the Evidence row (#9154).
