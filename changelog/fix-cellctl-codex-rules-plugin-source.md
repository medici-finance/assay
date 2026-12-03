### Fixed
- `cellctl desk --harness codex` now reads the resident-rules fragment from the Assay plugin bundle installed in the Codex home, not from the cell's repository, so adopter cells get the block. A stale block is replaced by version stamp inside the Assay bindings delimiters, content outside them is kept, and a missing fragment is a NOTICE naming the plugin path tried (#8116).
