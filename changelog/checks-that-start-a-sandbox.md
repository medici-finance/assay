### Fixed
- `check-floor.sh` no longer lets a row that needs a sandbox of its own skip itself: where none starts, the row fails and says why. The rows after such a row still run.
- The parity suite of `cellctl` compares confined cells as on a host without bubblewrap when it runs inside a sandbox, where bubblewrap cannot start another one. A bubblewrap that is broken in any other way is still a failure.
- The `deadline` control of the regression floor finds its place in `shell_test.go` again. Since the shell is looked up first it had found nothing, so the control ended with an error.
