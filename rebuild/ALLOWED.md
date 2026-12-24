# Allowed differences

Fixed before any building started. The comparer (`lab/tape/run.go`, `mask`) removes these and nothing else.
Everything not listed is a difference and fails the case.

1. A timestamp that falls inside the run's own window (start minus 2 s to end plus 2 s, on the run's clock,
   or on the wall clock for a child process that was started without the run's environment),
   in any of the forms the tools print, `20060102T150405Z` included.
2. A measured duration: a JSON field named `duration*`, `elapsed*`, `wall*` or `cpu*`, or a printed `12ms`, `12 ms` or `1.23s`.
3. A random identifier: a UUID, or the digits `os.MkdirTemp` / `os.CreateTemp` append to a name under `tmp/`.
4. The order of forge **reads** (many are concurrent). The set of reads, repeats included, must match.
   Writes must match in order, method, URL and body.
5. Files inside `.git/` and the Go build cache. What a command does to refs is checked by the case's own setup, not here.

Behaviour that looks wrong in the old build is reproduced and listed in `ODDITIES.md`. It is never quietly fixed.
