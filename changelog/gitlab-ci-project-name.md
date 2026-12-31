### Fixed

- **CI on your own GitLab knows which project it checks.** `statusgen init --forge gitlab` now writes
  jobs that pass the project's name. Before, statusgen took the name from the clone address, which it
  accepts only on gitlab.com or the server in `GITLAB_API_BASE`. A job has neither on a server of your
  own, so the first delivery record failed the lint with `gate-delivery-elsewhere`. In a project that you
  have already, add `--repo "${CI_MERGE_REQUEST_PROJECT_PATH}"` to the `statusgen --lint` line of
  `.gitlab-ci.yml`, and `--repo "${CI_PROJECT_PATH}"` to the `statusgen --root .` line.
