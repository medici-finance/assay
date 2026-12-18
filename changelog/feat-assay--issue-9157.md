### Fixed
- The `cellctl` raw-git identity test no longer fails when the runner's uid has no passwd entry (a container started with a bare numeric uid). Its `ssh -G` check now runs that uid as root in a fresh user namespace, keeping the same assertions. If no namespace is allowed, the subtest is skipped and the skip message gives the reason.
