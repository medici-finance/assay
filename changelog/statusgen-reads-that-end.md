### Fixed
- `statusgen`: a git read that gets no answer in time ends together with what git started for it, and so does one that runs when statusgen itself is told to end. After a Ctrl-C statusgen ends by that signal, so no caller takes its output for an answer. At a terminal git may still ask for a passphrase.
- `statusgen`: a failure of git is reported and doesn't count as the answer that something is absent. While git can't tell whether others use a checkout, it counts as shared.
