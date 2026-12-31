### Added
- `deskdispatch --run-checks` takes `--delivering-commit`, `--input-root` and `--timeout` and hands them to `statusgen verifyrun`.

### Fixed
- `statusgen verifyrun`: when more than one delivery of a brief has landed and none is named, it now lists them with commit and pull request before it runs anything, and says which one it uses. It used to take the latest without a word.
