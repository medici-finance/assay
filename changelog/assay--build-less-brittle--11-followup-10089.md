### Fixed
- The check that every `// regression:` tag is read as written no longer fails when one test file in the repository does not parse. It names that file, reports could-not-check, and still compares the tags in every other file.
