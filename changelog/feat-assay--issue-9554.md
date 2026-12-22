### Fixed

- On Linux, the `cellctl` lock-holder check no longer reads a running process as dead when `/proc` does not show it (`hidepid`, or `/proc` not mounted) or when only its first thread has exited, so a live holder's lock is not taken as stale (#9554).
- On Linux, a process-group cleanup check no longer reads a group as empty when `/proc` is mounted with `hidepid`, because a running member could be hidden. On such a host a group that holds only zombies is reported as still running (#9554).
