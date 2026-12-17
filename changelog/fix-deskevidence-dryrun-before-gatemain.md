### Fixed
- `deskevidence --dry-run` is no longer refused by the main-branch gate. A dry run of `--flip-verified` or `--remove-superseded` on `main`, or of any landing without `--root`, now prints the refusal a real run would meet and then previews the landing; it still writes nothing. Real runs keep the gate unchanged.
