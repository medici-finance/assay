### Fixed

- When a desk ends, or its window is closed, cellctl now stops what the desk left running: polling loops, daemons and test tmux servers that had left its process group. It stops only processes it can prove are that desk's own, names what it leaves apart from helpers marked to stay, and can be turned off with `CELL_STOP_STRAYS=off`. While something that a desk started still runs, the desk's scratch is not recorded as ended or reclaimed, also when that process shows no tie to it.
- `cellctl` now quotes the name of a process, and of a socket it listens on, wherever it names one: in the restart question and its commands, in `cellctl upgrade`, and in the scratch report. Before, a process could put control characters on your terminal through its name.
