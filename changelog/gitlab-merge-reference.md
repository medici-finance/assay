### Fixed

- `deskgitlab` and `deskfleet` also report a project's own merge commit template when it does not begin and end
  like GitLab's own. The board job reads the title and the number of the merge request there. With another
  template it can take a part of a brief for the whole.
