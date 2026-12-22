### Fixed

- Process-group cleanup checks, and the `cellctl` lock-holder check, now read a zombie (an exited process nobody has reaped) as dead, so a container whose PID 1 does not reap orphans no longer reports a finished cleanup as uncertain (#9215).
- The verifier container starts with `--init`: `statusgen verifyrun --open-bracket` prints it with the other container flags, `--in-container` passes it to `docker run`, and the verifier instructions name it (#9215).
