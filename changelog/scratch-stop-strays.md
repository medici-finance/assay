### Fixed

- When a desk ends, or its window is closed, cellctl now stops what the desk left running: polling loops, daemons and test tmux servers that had left its process group. It stops only processes it can prove are that desk's own, names any it leaves, and can be turned off with `CELL_STOP_STRAYS=off`.
