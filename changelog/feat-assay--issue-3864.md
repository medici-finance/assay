### Fixed
- `statusgen` grouped DORA (`--dora` and the roadmap stream-page tile): each group's change failure rate now counts the findings dated inside the stated window, resolved or not, instead of every currently-open finding. Numerator and denominator are both windowed, so a group's rate no longer grows with its open backlog.
