### Fixed
- `statusgen` grouped DORA (`--dora` and the roadmap stream-page tile): each group's change failure rate now counts the findings dated inside the stated window, resolved or not, instead of every currently-open finding. Numerator and denominator are both windowed, so a group's rate no longer grows with its open backlog.
- The brittle-mark contract (`docs/contracts.md`, Brittle marks) now says so for its `F-brittle-<module>` entry: the board lists it until it is resolved, and the change-fail proxy counts it only in a window that holds its `date`.
