### Fixed

- `statusgen`: a bracketed token in a Verify row's `#` cell (for example `1 [trivially-green]`) no longer takes the row's name or rule, so the notice ratchet reports a new finding on such a row. Lint lines now write `[` in that cell as `\x5b` and double each backslash.
- `statusgen`: a closed-at-base lookup that fails now treats no brief as historical, and every finding is listed. Under `--diff-base` the lookup reads that run's own merge-base.
- `statusgen`: an added brief that reuses the stream and number of a closed record is no longer summarised as historical.
- `statusgen`: the notice-ratchet summary counts only the changed briefs it compared, and reports changed briefs closed at the base on a separate line.
