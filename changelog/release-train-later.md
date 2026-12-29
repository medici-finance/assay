### Fixed
- The release train takes a pin out of its draft only when nobody pushed to it while its reviews and checks were read. A change request that arrives at that time counts as well.
- `.assay-repin.yaml`: text that a pattern takes over from the old file stays as it is, also when it looks like `{new}`. An edit of the rules file itself is refused.

### Changed
- A release of the train asks the standing orders once more after its approval (staged). An order that was merged while the release waited then stops it before anything is published.
- The train's issue also names a release that has waited too long for its approval, and no longer sends a new message every hour for the same open pull request.
