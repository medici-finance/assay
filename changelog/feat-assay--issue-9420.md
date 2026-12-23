### Changed
- A test now holds `statusgen --lint` to printing `cmd-marker-ambiguous` for a Verify row whose
  Command cell has one command and several single-word mentions, which `statusgen verifyrun` does
  not run without a `cmd:` marker. Lint and runner output are unchanged.
