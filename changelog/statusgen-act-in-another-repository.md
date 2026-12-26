### Changed
- `statusgen`: where a run stopped for a person's approval of changed checks, the board first asks whether that approval is on record since. If it is, the next step is a new run by the verify desk, also while the issue that asked for it stays open.
- `statusgen`: the board reads the state and the labels of issues in other repositories that a brief waits for. It keeps no title or text of them, and a CI job goes on reading its own repository only.
