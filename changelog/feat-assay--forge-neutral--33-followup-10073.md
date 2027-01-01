### Fixed
- `assay-inbox.sh` compiles its jq programs again on a machine with jq 1.6, such as Debian 12. It had come to use two things that only a newer jq accepts.
