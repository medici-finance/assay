### Added

- A `Hold-until: #<number>` line in a pull request description now holds the change until that pull request of the same repository has merged: `deskflip`, `deskpost ready` and `deskautolane merge` refuse, and `deskboard` shows it as BLOCKED instead of recommending a flip or a merge. A hold line that cannot be read, or that names a pull request that cannot be read, refuses (#8391).
