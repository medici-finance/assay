### Fixed

- The desk tools' tests no longer leave compiled binaries in the temp folder. Each package that builds its binary under test now removes the build folder when its test binary ends, and a guard test reports a new temp-root folder that nothing removes (#10416). A test run that is killed, times out or panics still leaves its folder.
