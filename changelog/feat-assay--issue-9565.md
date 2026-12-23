### Fixed

- `deskevidence --evidence-file` refuses a target under `docs/streams/verify-outcomes/` and names `--outcome-record`. It used to commit a record as given, so an incomplete recheck record the other route refuses could still land.
- `deskevidence --evidence-file` without `--brief-path` refuses to replace a brief whose text outside `## Evidence` differs from the target branch's copy. A run admitted on an older version of the brief could overwrite a newer one.
