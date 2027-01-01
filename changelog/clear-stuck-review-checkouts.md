### Fixed
- `deskwt prune` can again remove finished review checkouts that carry a copy of
  the desk's own credential helper under `https://<host>:443`. Git copies a
  worktree's settings into every worktree cut from it, so one desk home with that
  entry made all its review checkouts impossible to remove. Nobody has to edit a
  configuration file: the entry is accepted only when it is exactly the helper
  that `deskwt` wrote for that checkout. Anything else still keeps the checkout.
