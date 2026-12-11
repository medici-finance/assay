### Fixed
- `statusgen receipt` and `statusgen --eligibility --consumer-receipts --forge` no longer report a false `producer-unreadable` when `--root` is relative, including the default `.`. The producer brief path is now resolved against the repository top whatever the working directory, and the delivering-PR history read uses the same repository-relative path.
