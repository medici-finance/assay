### Added

- The verify-runner image now ships `node` (Debian `nodejs` 18.20.4) and `pdftotext` (Debian `poppler-utils` 22.12.0), each at an exact pin together with all 35 packages they pull in, and its capability probe runs `node --version` and `pdftotext -v` so a release whose runner lacks either stops before any push. Verify rows that run a page's script with `node` or check a rendered PDF's text with `pdftotext` no longer exit 127 offline and get recorded could-not-run.
