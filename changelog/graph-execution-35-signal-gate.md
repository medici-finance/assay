### Added

- `deskdispatch --signal-gate` decides one node of a signal-pattern run before it runs: it reads the pattern pinned to an expected sha256, refuses a run whose class, trigger or ref its class does not admit, refuses a node off the class's route, and holds a run whose source is dead or unchecked. Exit 0 (admit) is the only gate result a caller may proceed on; `--help` and `--version` exit 0 with no verdict. Nothing calls it yet; the pattern spec's §4.3 now states what an activating brief must bind.
