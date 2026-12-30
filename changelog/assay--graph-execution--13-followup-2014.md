### Fixed

- Checks 2 and 3 of graph-execution/13 test only the package that holds their test, and each requires the line that says its test passed. Before, each went through every package and passed even when its test did not exist.
