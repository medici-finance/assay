### Fixed

- The verifyloop durable-push tests and the Git-environment fixture repository no longer follow a caller-exported `GIT_DIR`, `GIT_WORK_TREE` or `GIT_INDEX_FILE`: the refusing pre-push hook test stops the push as intended, and the fixture's commits stay out of the caller's repository (#3834).
