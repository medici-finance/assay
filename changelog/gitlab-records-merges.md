### Added

- **On GitLab the board records a merge by itself.** The board job that `statusgen init --forge gitlab`
  writes now records the brief that a merge delivered, so the verify desk is offered it. Before, it stayed
  at `todo` until somebody ran `deskreconcile`. The job finds the brief in the merge commit: `deskgitlab`
  and `deskfleet` set a merge commit template that has the description in it. In a project that you have
  already, replace the `statusgen-regen` job in `.gitlab-ci.yml` before you set the template: with the
  template alone nothing is recorded. If nobody edited that file, remove it and run
  `statusgen init --forge gitlab` again. "How the board learns of a merge" in
  `docs/adopting-assay-gitlab.md` has the steps, also for a file with changes of your own.
