### Fixed
- The release workflow's test matrix now checks out full history and tags, so the statusgen flip-corpus tests can resolve their corpus commits. Before, the shallow checkout failed `test (statusgen)` and no release was cut.
