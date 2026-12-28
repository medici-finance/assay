### Added
- `deskinbox merge` shows the driver the pull requests that the review desk released and that nothing
  holds, with risky ones marked, and merges the ones he picks. The others are named with what they wait
  for. Each is read again right before its merge, and one that changed since the list was made is left out.
  The answer `all` leaves out the risky ones, and `everything` takes them, too, after it named them again.

### Changed
- `.assay-surfaces` names every place of this repository that decides, checks, merges, signs, builds or
  ships something, or tells agents what to do.
