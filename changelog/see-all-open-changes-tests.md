### Fixed
- `deskmonitor pr` tells what it finds when it reads a pull request in full only after its push or opening was reported. Checks that had finished in between, or a verdict, gave no event.
- `deskmonitor pr` no longer reports `merge-state UNKNOWN -> X` for a new pull request only because the monitor had not read it yet. `DIRTY` and `BEHIND` are still reported, because they ask for work.
- `deskmonitor pr` takes a queue of exactly 1000 open pull requests as the whole queue. It was reported as cut and gave no events.
- The deskd shortlist scans up to 1000 open pull requests of a repository, where it stopped at 250. When there are more, the page says so and for how many repositories.
