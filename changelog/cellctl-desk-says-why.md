### Fixed

- `cellctl up` shows why a role did not start. A `cellctl desk` that ends before
  its role child starts leaves the error it printed, as one bounded line without
  anything that looks like a credential, and `up` puts it in the role's row at once. Before, the
  row said only that the role lease was released or, after two minutes, never
  taken, and the reason was in a window that had closed.
- `cellctl desk <cell> verify-desk` makes a per-session verify root again when
  its folder is gone while git still has it locked with `cellctl`'s own lock for
  that cell. Before, it stopped on git's "missing but locked worktree". A tree
  somebody else locked, one that was at a commit `origin/main` does not have, or
  one whose record cannot be read, is still refused.
