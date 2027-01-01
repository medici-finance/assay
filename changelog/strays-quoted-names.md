### Fixed

- `cellctl` now quotes the name of a process, and of a socket it listens on, wherever it names one: in the restart question and its commands, in `cellctl upgrade`, and in the scratch report. Before, a process could put control characters on your terminal through its name.
