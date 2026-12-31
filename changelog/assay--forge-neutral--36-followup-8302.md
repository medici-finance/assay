### Fixed

- The test of the fact reader's authority boundary shows again that the forge snapshot which statusgen takes through its own `deskread` has no other source: where that `deskread` is missing, the snapshot is unread, and no credential, forge address, `gh` or `deskread` on `PATH` is used in its place. Requests that other parts of statusgen make themselves, such as the read of a cut merge request text in a GitLab job, are not covered by this test.
