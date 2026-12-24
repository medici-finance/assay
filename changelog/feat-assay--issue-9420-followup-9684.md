### Fixed

- `statusgen --lint` prints a `cmd-marker-ambiguous` notice for a Verify row whose Command cell is empty and whose Expect cell is not. The witness runner refuses such a row, and the lint said nothing about it.
