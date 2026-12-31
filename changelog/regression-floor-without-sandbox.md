### Fixed
- The regression floor (`check-floor.sh`) can run without a sandbox on Linux and macOS. The row for #1418 checks what happens when the shell never starts a check. The runner suite still exercises the sandbox separately.
- The runner recognizes additional missing-tool diagnostics on macOS.
