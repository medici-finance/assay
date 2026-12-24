### Fixed

- `deskevidence --evidence-file` no longer overwrites lines the target branch gained after the local copy was taken: a whole-file brief landing that would remove or rewrite a line under `## Evidence` is refused (use `--brief-path`), and so is a landing of a stream `README.md` without a briefs table that would remove a line other than the table line of a row named with `--row`. `--allow-shrink` still permits an intended removal.
