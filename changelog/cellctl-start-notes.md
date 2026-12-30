### Fixed

- `cellctl up` also shows why a role did not start when its launch is refused over
  `CELL_ROLE_SECRETS`. Before, it waited and said only that no role lease was
  taken.
- The JSON that `cellctl cache`, a launch and `deskdispatch` print about the Go
  cache writes DEL, C1 and bidi characters in the name of a cache entry as JSON
  escapes, so that such a name cannot act on the terminal. The value is the same.
- `cellctl` refuses `TMUX_SESSION` names that tmux takes for a client or a
  console: `client-<number>`, `tty1`, `ttyS0`.
