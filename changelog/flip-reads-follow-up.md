### Changed
- One outcome of `deskpr update` and `deskpr edit` without `--pr` is different
  since they read the change once on GitHub: the second, single read of that
  change is no longer made, so a 403 or 502 on it no longer stops the command
  with exit 6. The other checks are the same.

### Fixed
- A read made of several requests no longer sends 2 at once when the host's 8
  shared places for forge requests are taken. This is about `deskflip`,
  `deskpr`, `deskfile`, `deskclose` and `deskreply`. `deskclose superseded` can
  still have 2 requests in flight then, as before.
- `deskclose manifest` gives its shared place back while it waits for its write
  budget.
