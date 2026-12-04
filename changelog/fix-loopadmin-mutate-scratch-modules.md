### Fixed
- The loopadmin mutation gate builds again: its scratch copy now resolves sibling modules reached through a relative `replace` (such as `../perfrec`) the way the real build does, so mutants compile and are scored instead of every one reporting "does not build". An unmutated control build now runs first; if it fails, the gate reports the harness as broken and scores no mutant.
