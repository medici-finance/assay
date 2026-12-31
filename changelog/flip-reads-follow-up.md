### Changed
- One outcome of `deskpr update` without `--pr` is different since it reads the
  change once on GitHub: the second, single read of that change is no longer
  made, so a 403 or 502 on it no longer stops the push with exit 6. The other
  checks before the push are the same.

### Fixed
- A `deskflip`, `deskpr`, `deskfile`, `deskclose` or `deskreply` command that
  finds the host's 8 shared places for forge requests taken now always reads one
  request at a time. A read made of several requests could send 2 at once.
- `deskclose manifest` gives its shared place back while it waits for its write
  budget.
