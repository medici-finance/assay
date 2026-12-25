### Fixed
- `cellctl` terminal tests no longer fail now and then with empty output. The helper closed the terminal as soon as the command ended, before it had read everything; it now reads to the end first.
