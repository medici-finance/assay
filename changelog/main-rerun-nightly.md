### Added
- A workflow, `main-rerun.yml`, runs the checks of delivered briefs on main again every night. A pass on record does not go stale when a file that its check reads changes; this names the brief whose check fails since. It is red until the check is repaired, lists what it left out with the reasons, and writes nothing.
- `statusgen verifyrun --build-cache <dir>` gives a Go build cache that every check starts from and none can write.
