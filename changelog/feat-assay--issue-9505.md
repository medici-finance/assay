### Fixed
- Every dispatched worker, reviewer and verifier prompt now carries a common clause on stopping processes: stop only by a recorded process id, never with `pkill`, `killall` or a `kill` fed by `pgrep`. A mis-shaped pattern match could stop other sessions' work on the same host. (#9505)
