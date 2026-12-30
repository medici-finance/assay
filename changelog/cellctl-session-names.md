### Fixed
- `cellctl` refuses more values of `TMUX_SESSION` that tmux reads as something else: a `\`, a `$` in front, a `;` at the end, a `#` that tmux expands, and the name of a terminal. With `$0`, `cellctl down` ended whatever session had that id. The refusal says which names are not possible and how to change one.
- A cell with a refused name (a `.` or a `:` included) does not load until the name is changed with `cellctl set <cell> TMUX_SESSION=<name>`. A session that still runs under the old name has to be ended by hand; `docs/cellctl.md` has the two commands.
- The attach line that `cellctl desk` prints for a scrubbed cell works as pasted when the cells root has a space in its path.
