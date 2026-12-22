### Fixed
- The `cellctl` shell oracle is shellcheck-clean under shellcheck 0.12.0: its `grep -q` checks no longer read from a pipe under `pipefail` (SC2337), so `TestOracleShellcheckClean` passes there, and the symlink and Codex skills checks can no longer flip on a SIGPIPE race when the producer writes more than the pipe buffer.
