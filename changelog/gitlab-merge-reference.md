### Fixed

- `deskgitlab` and `deskfleet` also report a project's own merge commit template when its last line is not
  `See merge request %{reference}`. The board job reads the number of the merge request there. Without it, it can
  take a merge that is only a part of a brief for another one.
